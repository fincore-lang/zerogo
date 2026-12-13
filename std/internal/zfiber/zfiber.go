// Package zfiber implements a zero-GC cooperative M:1 epoll fiber scheduler
// and channel runtime over one-shot delimited continuations (modeled directly
// after FinCore's algebraic `Sched` effect and `std/fiber/fiber.fc`).
package zfiber

import (
	"internal/runtime/syscall/linux"
	"unsafe"
)

const (
	maxFibers   = 128
	stackSize   = 65536 // 64 KiB per fiber (demand-paged by Linux mmap)
	opYield     = 1
	opWaitFD    = 2
	mainWaitTag = 0xFFFF

	stateFree   = 0
	stateReady  = 1
	stateWaitFD = 2
)

// Compiler intrinsics lowered directly to fMIR by golower.
func copyEnv(fn func(), dst uintptr, n uintptr) func()             { return fn }
func contStart(contPtr uintptr, stackTop uintptr, fn func()) uint64 { return 0 }
func contYield(op uint64, arg0 uint64, arg1 uint64) uint64          { return 0 }
func contResume(contPtr uintptr, resumeVal uint64) uint64           { return 0 }
func memCopy(dst uintptr, src uintptr, n uintptr)                   {}
func memZero(dst uintptr, n uintptr)                                {}
func addrOfU64(p *uint64) uintptr                                   { return 0 }
func sliceDataPtr(b []byte) uintptr                                 { return 0 }

type fiberSlot struct {
	state     int
	started   bool
	waitFD    int
	resumeVal uint64
	fn        func()
	cont      [20]uint64
	env       [16]uint64 // private capture pointers, valid until this slot finishes
}

var (
	inited         bool
	epfd           int
	stackSlab      uintptr
	slots          [maxFibers]fiberSlot
	readyRing      [maxFibers * 2]int
	readyHead      int
	readyTail      int
	readyCount     int
	activeCount    int
	waitFDCount    int
	highWater      int
	inFiber        bool
	curSlot        int
	mainWaitFD     int
	mainWaitDone   bool
	mainWaitRes    int
)

func ensureInit() {
	if inited {
		return
	}
	inited = true
	mainWaitFD = -1
	fd, errno := linux.EpollCreate1(linux.EPOLL_CLOEXEC)
	if errno == 0 {
		epfd = int(fd)
	} else {
		epfd = -1
	}
	// SYS_MMAP = 9, PROT_READ|PROT_WRITE = 3, MAP_PRIVATE|MAP_ANONYMOUS = 0x22
	slab, _, merr := linux.Syscall6(9, 0, uintptr(maxFibers*stackSize), 3, 0x22, ^uintptr(0), 0)
	if merr == 0 {
		stackSlab = slab
	}
}

func pushReady(slot int) {
	if readyCount >= len(readyRing) {
		return
	}
	readyRing[readyTail] = slot
	readyTail++
	if readyTail >= len(readyRing) {
		readyTail = 0
	}
	readyCount++
}

func popReady() (int, bool) {
	if readyCount == 0 {
		return 0, false
	}
	slot := readyRing[readyHead]
	readyHead++
	if readyHead >= len(readyRing) {
		readyHead = 0
	}
	readyCount--
	return slot, true
}

func EpollFD() int {
	ensureInit()
	return epfd
}

func epollArm(fd int, events uint32, tag uint64) uintptr {
	if epfd < 0 || fd < 0 {
		return 9 // EBADF
	}
	var ev linux.EpollEvent
	ev.Events = events | 0x40000000 // EPOLLONESHOT
	*(*uint64)(unsafe.Pointer(&ev.Data[0])) = tag
	errno := linux.EpollCtl(int32(epfd), linux.EPOLL_CTL_ADD, int32(fd), &ev)
	if errno == 17 { // EEXIST
		errno = linux.EpollCtl(int32(epfd), linux.EPOLL_CTL_MOD, int32(fd), &ev)
	}
	return errno
}

// Spawn schedules `fn` as a lightweight cooperative fiber (goroutine).
func Spawn(fn func(), envBytes uintptr) {
	if fn == nil {
		return
	}
	ensureInit()
	slot := -1
	for i := 0; i < maxFibers; i++ {
		if slots[i].state == stateFree {
			slot = i
			break
		}
	}
	if slot < 0 {
		// All slots busy: step scheduler until one finishes.
		for slot < 0 {
			if !Step(true) {
				return
			}
			for i := 0; i < maxFibers; i++ {
				if slots[i].state == stateFree {
					slot = i
					break
				}
			}
		}
	}
	if slot+1 > highWater {
		highWater = slot + 1
	}
	slots[slot].state = stateReady
	slots[slot].started = false
	slots[slot].waitFD = -1
	slots[slot].resumeVal = 0
	if envBytes != 0 {
		if envBytes > 128 { panic("fiber capture overflow") }
		fn = copyEnv(fn, addrOfU64(&slots[slot].env[0]), envBytes)
	}
	slots[slot].fn = fn
	activeCount++
	pushReady(slot)
}

func pollEpoll(timeoutMs int) int {
	if epfd < 0 {
		return 0
	}
	var evBuf [32]linux.EpollEvent
	n, errno := linux.EpollWait(int32(epfd), evBuf[:], 32, int32(timeoutMs))
	if errno != 0 || n <= 0 {
		return 0
	}
	woken := 0
	for i := int32(0); i < n; i++ {
		tag := *(*uint64)(unsafe.Pointer(&evBuf[i].Data[0]))
		if tag == mainWaitTag {
			mainWaitDone = true
			mainWaitRes = 0
			mainWaitFD = -1
			woken++
		} else if tag < uint64(maxFibers) {
			sl := int(tag)
			if slots[sl].state == stateWaitFD {
				slots[sl].state = stateReady
				slots[sl].waitFD = -1
				slots[sl].resumeVal = 0
				if waitFDCount > 0 {
					waitFDCount--
				}
				pushReady(sl)
				woken++
			}
		}
	}
	return woken
}

// Step runs one ready fiber quantum or polls epoll for ready file descriptors.
func Step(allowBlock bool) bool {
	ensureInit()
	// Non-blocking epoll harvest first so newly ready I/O fibers get scheduled promptly.
	if waitFDCount > 0 || mainWaitFD >= 0 {
		pollEpoll(0)
	}
	if slot, ok := popReady(); ok {
		slots[slot].state = stateReady
		inFiber = true
		curSlot = slot
		var op uint64
		cptr := addrOfU64(&slots[slot].cont[0])
		if !slots[slot].started {
			slots[slot].started = true
			stackTop := stackSlab + uintptr(slot+1)*uintptr(stackSize)
			op = contStart(cptr, stackTop, slots[slot].fn)
		} else {
			op = contResume(cptr, slots[slot].resumeVal)
		}
		inFiber = false

		if op == 0 {
			slots[slot].state = stateFree
			slots[slot].started = false
			slots[slot].waitFD = -1
			slots[slot].fn = nil
			if activeCount > 0 {
				activeCount--
			}
		} else if op == opYield {
			slots[slot].state = stateReady
			slots[slot].resumeVal = 0
			pushReady(slot)
		} else if op == opWaitFD {
			wfd := int(slots[slot].cont[4])
			wev := uint32(slots[slot].cont[5])
			slots[slot].state = stateWaitFD
			slots[slot].waitFD = wfd
			waitFDCount++
			if err := epollArm(wfd, wev, uint64(slot)); err != nil {
				slots[slot].state = stateReady
				slots[slot].waitFD = -1
				slots[slot].resumeVal = 1
				if waitFDCount > 0 {
					waitFDCount--
				}
				pushReady(slot)
			}
		}
		return true
	}

	if allowBlock && (waitFDCount > 0 || mainWaitFD >= 0) {
		pollEpoll(10)
		return true
	}
	return false
}

// Yield cooperatively yields execution to the next ready fiber.
func Yield() {
	if inFiber {
		_ = contYield(opYield, 0, 0)
		return
	}
	ensureInit()
	if !Step(true) {
		ts := [2]int64{0, 100000}
		_, _, _ = linux.Syscall6(35, uintptr(unsafe.Pointer(&ts[0])), 0, 0, 0, 0, 0) // SYS_NANOSLEEP
	}
}

// WaitFD suspends the current fiber (or steps scheduler on main) until fd is ready
// for `events` (EPOLLIN / EPOLLOUT) or woken by WakeFD (returns non-zero if closed).
func WaitFD(fd int, events uint32) int {
	ensureInit()
	if inFiber {
		return int(contYield(opWaitFD, uint64(fd), uint64(events)))
	}
	mainWaitFD = fd
	mainWaitDone = false
	mainWaitRes = 0
	if err := epollArm(fd, events, mainWaitTag); err != nil {
		mainWaitFD = -1
		return 1
	}
	for !mainWaitDone {
		if !Step(true) {
			break
		}
	}
	mainWaitFD = -1
	return mainWaitRes
}

// WakeFD immediately wakes any fiber (or main) waiting on fd (e.g. on Close()).
func WakeFD(fd int) {
	if !inited || fd < 0 {
		return
	}
	if epfd >= 0 {
		_ = linux.EpollCtl(int32(epfd), linux.EPOLL_CTL_DEL, int32(fd), nil)
	}
	if mainWaitFD == fd {
		mainWaitDone = true
		mainWaitRes = 1
		mainWaitFD = -1
	}
	for i := 0; i < highWater; i++ {
		if slots[i].state == stateWaitFD && slots[i].waitFD == fd {
			slots[i].state = stateReady
			slots[i].waitFD = -1
			slots[i].resumeVal = 1
			if waitFDCount > 0 {
				waitFDCount--
			}
			pushReady(i)
		}
	}
}
