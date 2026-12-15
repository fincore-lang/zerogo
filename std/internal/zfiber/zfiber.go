// Package zfiber implements a zero-GC M:N epoll fiber scheduler and thread-safe
// channel runtime over one-shot delimited continuations (modeled directly after
// FinCore's algebraic `Sched` effect and `std/fiber/fiber.fc`).
//
// Fiber state machine (strictly enforced under `schedLock`):
//   stateFree(0) -> stateReady(1) -> stateRunning(2) -> stateFree(0)
//                                       |        ^
//                                       v        |
//                                  stateWaitFD(3)
//
// Invariant: at most ONE OS thread owns a fiber in `stateRunning` at any moment.
// Active continuation identity is read in 1 cycle from R15 via `curContPtr()`,
// eliminating global TLS/slot races across arbitrary OS thread migrations.
package zfiber

import (
	"internal/zsys"
	"sync/atomic"
	"unsafe"
)

const (
	defaultMaxFibers   = 16384
	defaultMaxPollFDs  = 16384
	maxWorkers         = 16
	defaultStackSize   = 65536 // default 64 KiB per fiber (overridden by compiler call-graph sizing)
	workerStackSize    = 65536 // 64 KiB per OS worker thread (demand-paged)
	defaultEnvBytes    = 512   // default capture stride (overridden by compiler maxClosureEnvBytes)

	opYield     = 1
	opWaitFD    = 2
	opPark      = 3
	wakeTag     = uint64(0xFFFFFFFE)
	mainWaitTag = uint64(0xFFFFFFFF)
	fdTagBase   = uint64(0x100000000)

	stateFree     = 0
	stateReady    = 1
	stateRunning  = 2
	stateWaitFD   = 3
	stateWaitChan = 4

	sysMmap             = 9
	sysSchedYield       = 24
	sysNanosleep        = 35
	sysRead             = 0
	sysWrite            = 1
	sysFutex            = 202
	sysSchedGetaffinity = 204
	sysEventfd2         = 290

	futexWaitPrivate = 128
	futexWakePrivate = 129
)

// Compiler intrinsics lowered directly to fMIR by golower.
func copyEnv(fn func(), dst uintptr, n uintptr) func()                  { return fn }
func contStart(contPtr uintptr, stackTop uintptr, fn func()) uint64      { return 0 }
func contYield(op uint64, arg0 uint64, arg1 uint64) uint64               { return 0 }
func contResume(contPtr uintptr, resumeVal uint64) uint64                { return 0 }
func curContPtr() uintptr                                                { return 0 }
func threadSpawn(stackTop uintptr, fn func(uintptr), arg uintptr) uintptr { return 0 }
func memCopy(dst uintptr, src uintptr, n uintptr)                        {}
func memZero(dst uintptr, n uintptr)                                     {}
func addrOfU64(p *uint64) uintptr                                        { return 0 }
func sliceDataPtr(b []byte) uintptr                                      { return 0 }
func configuredMaxFibers() int                                           { return defaultMaxFibers }
func configuredMaxPollFDs() int                                          { return defaultMaxPollFDs }
func configuredStackSize() int                                           { return defaultStackSize }
func configuredEnvBytes() int                                            { return defaultEnvBytes }

type fiberSlot struct {
	state     int
	started   bool
	waitFD    int
	resumeVal uint64
	unbufDone uint32
	fn        func()
	// cont[0..7]: continuation state (rsp/state/yield args)
	// cont[8..9]: per-fiber physical region arena {regChunk, regCur} (preserved across reuse)
	// cont[10..14]: per-fiber panic/defer state {panicHead, panicActive, panicVal0, panicVal1, recoverAllow}
	cont [20]uint64
}

type fdPollSlot struct {
	registered bool
	readSlot   int32 // -1=none, -2=main, 0..capFibers-1=fiber
	writeSlot  int32
	readyEv    uint32
}

var (
	capFibers       int
	capPollFDs      int
	capStackSize    int
	capEnvBytes     int
	fdTable         []fdPollSlot
	initState       uint32 // 0=uninit, 1=initing, 2=ready
	schedLock       uint32
	pollLock        uint32
	pollBusy        uint32
	workEpoch       uint32
	slotFreeEpoch   uint32
	mainWaitEpoch   uint32
	maxProcs        int32
	spawnedWorkers  int32
	runningCount    int32
	activeCountAtom int32
	readyCountAtom  int32
	mainWaitDoneAt  uint32

	epfd            int
	wakeFD          int
	envSlab         uintptr
	stackSlab       uintptr
	workerStackSlab uintptr
	slots           []fiberSlot
	parkWake        []uint32
	nextFreeHint    int
	readyRing       []int
	readyHead       int
	readyTail       int
	readyCount      int
	activeCount     int
	waitFDCount     int
	highWater       int
	mainWaitFD      int
	mainWaitRes     int
	mainUnbufDone   uint32
)

func schedLockAcquire() {
	spins := 0
	for !atomic.CompareAndSwapUint32(&schedLock, 0, 1) {
		spins++
		if spins >= 64 {
			spins = 0
			_, _, _ = zsys.Syscall6(sysSchedYield, 0, 0, 0, 0, 0, 0)
		}
	}
}

func schedLockRelease() {
	atomic.StoreUint32(&schedLock, 0)
}

func tryPollLock() bool {
	return atomic.CompareAndSwapUint32(&pollLock, 0, 1)
}

func pollUnlock() {
	atomic.StoreUint32(&pollLock, 0)
}

func futexWait(addr *uint32, expected uint32, timeoutNs int64) {
	ts := [2]int64{timeoutNs / 1000000000, timeoutNs % 1000000000}
	_, _, _ = zsys.Syscall6(sysFutex, uintptr(unsafe.Pointer(addr)), futexWaitPrivate, uintptr(expected), uintptr(unsafe.Pointer(&ts[0])), 0, 0)
}

func futexWake(addr *uint32, n int32) {
	_, _, _ = zsys.Syscall6(sysFutex, uintptr(unsafe.Pointer(addr)), futexWakePrivate, uintptr(n), 0, 0, 0)
}

func wakeEventFD() {
	if wakeFD < 0 {
		return
	}
	var one uint64 = 1
	_, _, _ = zsys.Syscall6(sysWrite, uintptr(wakeFD), uintptr(unsafe.Pointer(&one)), 8, 0, 0, 0)
}

func drainEventFD() {
	if wakeFD < 0 {
		return
	}
	var val uint64
	_, _, _ = zsys.Syscall6(sysRead, uintptr(wakeFD), uintptr(unsafe.Pointer(&val)), 8, 0, 0, 0)
}

func notifyWork() {
	atomic.AddUint32(&workEpoch, 1)
	if atomic.LoadInt32(&spawnedWorkers) > 0 {
		futexWake(&workEpoch, 1)
		if atomic.LoadUint32(&pollBusy) != 0 {
			wakeEventFD()
		}
	}
}

// currentSlot identifies the active fiber slot in O(1) from R15 (curContPtr),
// returning -1 when executing on the main thread or scheduler loop.
func currentSlot() int {
	if capFibers < 2 {
		return -1
	}
	cp := curContPtr()
	if cp == 0 {
		return -1
	}
	base := addrOfU64(&slots[0].cont[0])
	if cp < base {
		return -1
	}
	stride := addrOfU64(&slots[1].cont[0]) - base
	if stride == 0 {
		return -1
	}
	idx := int((cp - base) / stride)
	if idx < 0 || idx >= capFibers {
		return -1
	}
	return idx
}

func currentDonePtr() *uint32 {
	sl := currentSlot()
	if sl >= 0 {
		return &slots[sl].unbufDone
	}
	return &mainUnbufDone
}

func alignUp(n uintptr, a uintptr) uintptr {
	return (n + a - 1) &^ (a - 1)
}

func MaxFibers() int {
	ensureInit()
	return capFibers
}

func MaxPollFDs() int {
	ensureInit()
	return capPollFDs
}

func StackSize() int {
	ensureInit()
	return capStackSize
}

func MaxEnvBytes() int {
	ensureInit()
	return capEnvBytes
}

func ensureInit() {
	if atomic.LoadUint32(&initState) == 2 {
		return
	}
	if atomic.CompareAndSwapUint32(&initState, 0, 1) {
		cf := configuredMaxFibers()
		if cf < 256 {
			cf = defaultMaxFibers
		}
		p2 := 256
		for p2 < cf && p2 < (1<<20) {
			p2 <<= 1
		}
		cf = p2
		cp := configuredMaxPollFDs()
		if cp < 256 {
			cp = defaultMaxPollFDs
		}
		cs := configuredStackSize()
		if cs < 16384 {
			cs = 16384
		}
		cs = int(alignUp(uintptr(cs), 4096))
		ce := configuredEnvBytes()
		if ce < 64 {
			ce = 64
		}
		ce = int(alignUp(uintptr(ce), 64))

		var zeroSlot fiberSlot
		var zeroFD fdPollSlot
		var zeroU32 uint32
		var zeroInt int
		var zeroSel *SelectCase
		szSlots := alignUp(uintptr(cf)*unsafe.Sizeof(zeroSlot), 64)
		szPark := alignUp(uintptr(cf)*unsafe.Sizeof(zeroU32), 64)
		szReady := alignUp(uintptr(cf*2)*unsafe.Sizeof(zeroInt), 64)
		szFD := alignUp(uintptr(cp)*unsafe.Sizeof(zeroFD), 64)
		szWait := alignUp(uintptr(cf+1)*unsafe.Sizeof(zeroSel), 64)
		szChosen := alignUp(uintptr(cf+1)*unsafe.Sizeof(zeroSel), 64)
		szEnv := alignUp(uintptr(cf)*uintptr(ce), 64)
		metaSize := alignUp(szSlots+szPark+szReady+szFD+szWait+szChosen+szEnv, 4096)
		totalSize := metaSize + uintptr(cf)*uintptr(cs)

		// Single mmap at startup for all scheduler tables + capture slab + demand-paged fiber stacks (0 late syscalls).
		// PROT_READ|PROT_WRITE = 3, MAP_PRIVATE|MAP_ANONYMOUS = 0x22
		slab, _, merr := zsys.Syscall6(sysMmap, 0, totalSize, 3, 0x22, ^uintptr(0), 0)
		if merr != 0 || slab == 0 {
			panic("zfiber: startup mmap failed")
		}
		off := uintptr(0)
		slots = unsafe.Slice((*fiberSlot)(unsafe.Pointer(slab+off)), cf)
		off += szSlots
		parkWake = unsafe.Slice((*uint32)(unsafe.Pointer(slab+off)), cf)
		off += szPark
		readyRing = unsafe.Slice((*int)(unsafe.Pointer(slab+off)), cf*2)
		off += szReady
		fdTable = unsafe.Slice((*fdPollSlot)(unsafe.Pointer(slab+off)), cp)
		off += szFD
		waiting = unsafe.Slice((**SelectCase)(unsafe.Pointer(slab+off)), cf+1)
		off += szWait
		chosen = unsafe.Slice((**SelectCase)(unsafe.Pointer(slab+off)), cf+1)
		off += szChosen
		envSlab = slab + off
		stackSlab = slab + metaSize
		capFibers = cf
		capPollFDs = cp
		capStackSize = cs
		capEnvBytes = ce

		mainWaitFD = -1
		epfd = -1
		wakeFD = -1
		if atomic.LoadInt32(&maxProcs) <= 0 {
			atomic.StoreInt32(&maxProcs, 1)
		}
		epfd = pollCreate()
		// SYS_eventfd2(0, EFD_NONBLOCK|EFD_CLOEXEC = 0x80800)
		wfd, _, werr := zsys.Syscall6(sysEventfd2, 0, 0x80800, 0, 0, 0, 0)
		if werr == 0 && epfd >= 0 {
			wakeFD = int(wfd)
			_ = pollAdd(epfd, wakeFD, PollIn, wakeTag)
		}
		atomic.StoreUint32(&initState, 2)
		return
	}
	for atomic.LoadUint32(&initState) != 2 {
		_, _, _ = zsys.Syscall6(sysSchedYield, 0, 0, 0, 0, 0, 0)
	}
}

func pushReadyLocked(slot int) {
	if readyCount >= len(readyRing) {
		panic("zfiber: ready ring overflow")
	}
	readyRing[readyTail] = slot
	readyTail++
	if readyTail >= len(readyRing) {
		readyTail = 0
	}
	readyCount++
	atomic.StoreInt32(&readyCountAtom, int32(readyCount))
}

func popReadyLocked() (int, bool) {
	if readyCount == 0 {
		return 0, false
	}
	slot := readyRing[readyHead]
	readyHead++
	if readyHead >= len(readyRing) {
		readyHead = 0
	}
	readyCount--
	atomic.StoreInt32(&readyCountAtom, int32(readyCount))
	return slot, true
}

// NumCPU queries Linux sched_getaffinity for available logical CPUs (>= 1).
func NumCPU() int {
	var mask [16]uint64
	n, _, err := zsys.Syscall6(sysSchedGetaffinity, 0, uintptr(unsafe.Sizeof(mask)), uintptr(unsafe.Pointer(&mask[0])), 0, 0, 0)
	if err != 0 || n == 0 {
		return 1
	}
	words := int(n / 8)
	if words > len(mask) {
		words = len(mask)
	}
	cnt := 0
	for i := 0; i < words; i++ {
		w := mask[i]
		for w != 0 {
			w &= w - 1
			cnt++
		}
	}
	if cnt < 1 {
		return 1
	}
	return cnt
}

// NumGoroutine returns the number of active goroutines (including main).
func NumGoroutine() int {
	return int(atomic.LoadInt32(&activeCountAtom)) + 1
}

// GOMAXPROCS configures the maximum number of OS worker threads executing fibers
// concurrently (1 = single-threaded M:1, >=2 = real M:N OS thread pool via clone).
func GOMAXPROCS(n int) int {
	ensureInit()
	schedLockAcquire()
	prev := int(atomic.LoadInt32(&maxProcs))
	if prev < 1 {
		prev = 1
	}
	if n > 0 {
		if n > maxWorkers {
			n = maxWorkers
		}
		atomic.StoreInt32(&maxProcs, int32(n))
		if n >= 2 {
			if workerStackSlab == 0 {
				ws, _, merr := zsys.Syscall6(sysMmap, 0, uintptr(maxWorkers*workerStackSize), 3, 0x22, ^uintptr(0), 0)
				if merr == 0 {
					workerStackSlab = ws
				}
			}
			for workerStackSlab != 0 && int(atomic.LoadInt32(&spawnedWorkers)) < n {
				wid := int(atomic.LoadInt32(&spawnedWorkers))
				stackTop := workerStackSlab + uintptr(wid+1)*uintptr(workerStackSize)
				tid := threadSpawn(stackTop, workerLoop, uintptr(wid))
				if tid == 0 {
					break
				}
				atomic.StoreInt32(&spawnedWorkers, int32(wid+1))
			}
		}
	}
	schedLockRelease()
	if n > 0 {
		atomic.AddUint32(&workEpoch, 1)
		futexWake(&workEpoch, maxWorkers)
		wakeEventFD()
	}
	return prev
}

func EpollFD() int {
	ensureInit()
	return epfd
}

func epollArm(fd int, events uint32, tag uint64) uintptr {
	if epfd < 0 || fd < 0 {
		return 9 // EBADF
	}
	return pollArm(epfd, fd, events, tag)
}

// Spawn schedules `fn` as a goroutine on the M:N fiber scheduler.
// Never silently drops tasks: if all slots are busy, yields/waits until a slot frees.
func Spawn(fn func(), envBytes uintptr) {
	if fn == nil {
		return
	}
	ensureInit()
	if envBytes > uintptr(capEnvBytes) {
		panic("fiber capture overflow")
	}
	for {
		schedLockAcquire()
		slot := -1
		for k := 0; k < capFibers; k++ {
			i := (nextFreeHint + k) & (capFibers - 1)
			if slots[i].state == stateFree {
				slot = i
				nextFreeHint = (i + 1) & (capFibers - 1)
				break
			}
		}
		if slot >= 0 {
			if slot+1 > highWater {
				highWater = slot + 1
			}
			slots[slot].state = stateReady
			parkWake[slot] = 0
			slots[slot].started = false
			slots[slot].waitFD = -1
			slots[slot].resumeVal = 0
			// Zero continuation control words & per-fiber panic state; preserve cont[8..9] region chunk!
			for k := 0; k < 8; k++ {
				slots[slot].cont[k] = 0
			}
			slots[slot].cont[10] = 0
			slots[slot].cont[11] = 0
			slots[slot].cont[12] = 0
			slots[slot].cont[13] = 0
			slots[slot].cont[14] = 0
			if envBytes != 0 {
				fn = copyEnv(fn, envSlab+uintptr(slot)*uintptr(capEnvBytes), envBytes)
			}
			slots[slot].fn = fn
			activeCount++
			atomic.StoreInt32(&activeCountAtom, int32(activeCount))
			pushReadyLocked(slot)
			schedLockRelease()
			notifyWork()
			return
		}
		ep := atomic.LoadUint32(&slotFreeEpoch)
		schedLockRelease()

		// All slots busy: yield or wait for a fiber to complete; never drop!
		if currentSlot() >= 0 {
			_ = contYield(opYield, 0, 0)
		} else if atomic.LoadInt32(&maxProcs) <= 1 || atomic.LoadInt32(&spawnedWorkers) == 0 {
			if !Step(true) {
				ts := [2]int64{0, 100000}
				_, _, _ = zsys.Syscall6(sysNanosleep, uintptr(unsafe.Pointer(&ts[0])), 0, 0, 0, 0, 0)
			}
		} else {
			notifyWork()
			futexWait(&slotFreeEpoch, ep, 1000000)
		}
	}
}

func registerPollFD(fd int) {
	if fd < 0 || fd >= capPollFDs {
		return
	}
	schedLockAcquire()
	fdTable[fd].registered = true
	fdTable[fd].readSlot = -1
	fdTable[fd].writeSlot = -1
	fdTable[fd].readyEv = 0
	schedLockRelease()
}

func pollEpoll(timeoutMs int) int {
	if epfd < 0 {
		return 0
	}
	var tags [32]uint64
	var evs [32]uint32
	n := pollWait(epfd, tags[:], evs[:], timeoutMs)
	if n <= 0 {
		return 0
	}
	woken := 0
	wokeMain := false
	schedLockAcquire()
	for i := 0; i < n; i++ {
		tag := tags[i]
		ev := evs[i]
		if tag == wakeTag {
			drainEventFD()
		} else if tag == mainWaitTag {
			mainWaitRes = 0
			mainWaitFD = -1
			atomic.StoreUint32(&mainWaitDoneAt, 1)
			wokeMain = true
			woken++
		} else if tag >= fdTagBase && tag < fdTagBase+uint64(capPollFDs) {
			fd := int(tag - fdTagBase)
			if !fdTable[fd].registered {
				continue
			}
			if (ev & PollIn) != 0 {
				rs := fdTable[fd].readSlot
				if rs >= 0 && int(rs) < capFibers {
					fdTable[fd].readSlot = -1
					sl := int(rs)
					if slots[sl].state == stateWaitFD {
						slots[sl].state = stateReady
						slots[sl].waitFD = -1
						slots[sl].resumeVal = 0
						if waitFDCount > 0 {
							waitFDCount--
						}
						pushReadyLocked(sl)
						woken++
					}
				} else if rs == -2 {
					fdTable[fd].readSlot = -1
					mainWaitRes = 0
					mainWaitFD = -1
					atomic.StoreUint32(&mainWaitDoneAt, 1)
					wokeMain = true
					woken++
				} else {
					fdTable[fd].readyEv |= PollIn
				}
			}
			if (ev & PollOut) != 0 {
				ws := fdTable[fd].writeSlot
				if ws >= 0 && int(ws) < capFibers {
					fdTable[fd].writeSlot = -1
					sl := int(ws)
					if slots[sl].state == stateWaitFD {
						slots[sl].state = stateReady
						slots[sl].waitFD = -1
						slots[sl].resumeVal = 0
						if waitFDCount > 0 {
							waitFDCount--
						}
						pushReadyLocked(sl)
						woken++
					}
				} else if ws == -2 {
					fdTable[fd].writeSlot = -1
					mainWaitRes = 0
					mainWaitFD = -1
					atomic.StoreUint32(&mainWaitDoneAt, 1)
					wokeMain = true
					woken++
				} else {
					fdTable[fd].readyEv |= PollOut
				}
			}
		} else if tag < uint64(capFibers) {
			sl := int(tag)
			if slots[sl].state == stateWaitFD {
				slots[sl].state = stateReady
				slots[sl].waitFD = -1
				slots[sl].resumeVal = 0
				if waitFDCount > 0 {
					waitFDCount--
				}
				pushReadyLocked(sl)
				woken++
			}
		}
	}
	schedLockRelease()
	if wokeMain {
		atomic.AddUint32(&mainWaitEpoch, 1)
		futexWake(&mainWaitEpoch, 1)
	}
	if woken > 0 {
		notifyWork()
	}
	return woken
}

// runOneReady pops at most one ready fiber (enforcing maxProcs concurrency limit)
// and executes a single continuation quantum on the calling OS thread.
func runOneReady(respectLimit bool) bool {
	schedLockAcquire()
	if respectLimit && runningCount >= atomic.LoadInt32(&maxProcs) {
		schedLockRelease()
		return false
	}
	slot, ok := popReadyLocked()
	if !ok {
		schedLockRelease()
		return false
	}
	if slots[slot].state != stateReady {
		schedLockRelease()
		return false
	}
	slots[slot].state = stateRunning
	runningCount++
	started := slots[slot].started
	if !started {
		slots[slot].started = true
	}
	fn := slots[slot].fn
	rval := slots[slot].resumeVal
	schedLockRelease()

	cptr := addrOfU64(&slots[slot].cont[0])
	var op uint64
	if !started {
		stackTop := stackSlab + uintptr(slot+1)*uintptr(capStackSize)
		op = contStart(cptr, stackTop, fn)
	} else {
		op = contResume(cptr, rval)
	}

	freedSlot := false
	requeued := false
	schedLockAcquire()
	if runningCount > 0 {
		runningCount--
	}
	if op == 0 {
		slots[slot].state = stateFree
		slots[slot].started = false
		slots[slot].waitFD = -1
		slots[slot].fn = nil
		if activeCount > 0 {
			activeCount--
			atomic.StoreInt32(&activeCountAtom, int32(activeCount))
		}
		freedSlot = true
	} else if op == opYield {
		slots[slot].state = stateReady
		slots[slot].resumeVal = 0
		pushReadyLocked(slot)
		requeued = true
	} else if op == opPark {
		if parkWake[slot] != 0 {
			parkWake[slot] = 0
			slots[slot].state = stateReady
			slots[slot].resumeVal = 0
			pushReadyLocked(slot)
			requeued = true
		} else {
			slots[slot].state = stateWaitChan
		}
	} else if op == opWaitFD {
		wfd := int(slots[slot].cont[4])
		wev := uint32(slots[slot].cont[5])
		if wfd >= 0 && wfd < capPollFDs && fdTable[wfd].registered {
			if (fdTable[wfd].readyEv & wev) != 0 {
				fdTable[wfd].readyEv &^= wev
				slots[slot].state = stateReady
				slots[slot].waitFD = -1
				slots[slot].resumeVal = 0
				pushReadyLocked(slot)
				requeued = true
			} else {
				slots[slot].state = stateWaitFD
				slots[slot].waitFD = wfd
				if (wev & PollIn) != 0 {
					fdTable[wfd].readSlot = int32(slot)
				}
				if (wev & PollOut) != 0 {
					fdTable[wfd].writeSlot = int32(slot)
				}
				waitFDCount++
			}
		} else {
			slots[slot].state = stateWaitFD
			slots[slot].waitFD = wfd
			waitFDCount++
			if err := epollArm(wfd, wev, uint64(slot)); err != 0 {
				slots[slot].state = stateReady
				slots[slot].waitFD = -1
				slots[slot].resumeVal = 1
				if waitFDCount > 0 {
					waitFDCount--
				}
				pushReadyLocked(slot)
				requeued = true
			}
		}
	}
	schedLockRelease()

	if freedSlot {
		atomic.AddUint32(&slotFreeEpoch, 1)
		futexWake(&slotFreeEpoch, 4)
	}
	if requeued {
		notifyWork()
	}
	return true
}

// workerLoop is the OS worker thread entry point for M:N parallel execution.
func workerLoop(wid uintptr) {
	id := int32(wid)
	for {
		mp := atomic.LoadInt32(&maxProcs)
		if id >= mp {
			ep := atomic.LoadUint32(&workEpoch)
			if id >= atomic.LoadInt32(&maxProcs) {
				futexWait(&workEpoch, ep, 5000000)
			}
			continue
		}

		if runOneReady(true) {
			continue
		}

		// No ready fiber right now: check epoll if we can become the single poller.
		schedLockAcquire()
		hasWaiters := waitFDCount > 0 || mainWaitFD >= 0
		hasReady := readyCount > 0
		schedLockRelease()

		if hasReady {
			continue
		}
		if hasWaiters && tryPollLock() {
			atomic.StoreUint32(&pollBusy, 1)
			timeout := 5
			if atomic.LoadInt32(&readyCountAtom) > 0 {
				timeout = 0
			}
			_ = pollEpoll(timeout)
			atomic.StoreUint32(&pollBusy, 0)
			pollUnlock()
			continue
		}

		ep := atomic.LoadUint32(&workEpoch)
		if atomic.LoadInt32(&readyCountAtom) == 0 {
			futexWait(&workEpoch, ep, 2000000)
		}
	}
}

var stepPollTick uint32

// Step runs one ready fiber quantum or polls epoll for ready file descriptors.
func Step(allowBlock bool) bool {
	ensureInit()
	// Avoid an epoll_wait(0) syscall before every single ready fiber quantum:
	// poll immediately only when the ready queue is empty or every 16 steps for fairness.
	needPoll := atomic.LoadInt32(&readyCountAtom) == 0
	if !needPoll {
		stepPollTick++
		if (stepPollTick & 15) == 0 {
			needPoll = true
		}
	}
	if needPoll {
		schedLockAcquire()
		hasWaiters := waitFDCount > 0 || mainWaitFD >= 0
		schedLockRelease()
		if hasWaiters && tryPollLock() {
			_ = pollEpoll(0)
			pollUnlock()
		}
	}

	if runOneReady(false) {
		return true
	}

	if allowBlock {
		schedLockAcquire()
		hasWaiters := waitFDCount > 0 || mainWaitFD >= 0
		schedLockRelease()
		if hasWaiters && tryPollLock() {
			atomic.StoreUint32(&pollBusy, 1)
			_ = pollEpoll(10)
			atomic.StoreUint32(&pollBusy, 0)
			pollUnlock()
			return true
		}
	}
	return false
}

// Park suspends the current fiber in stateWaitChan until wakeFiber(slot) is called.
// Safe against lost wakeups via parkWake[slot].
func Park() {
	if currentSlot() >= 0 {
		_ = contYield(opPark, 0, 0)
		return
	}
	Yield()
}

// Goexit terminates the calling goroutine (for worker fibers, completes the continuation;
// for the main goroutine, drives remaining goroutines until exit).
func Goexit() {
	if currentSlot() >= 0 {
		_ = contYield(0, 0, 0)
		return
	}
	for {
		if !Step(true) {
			if NumGoroutine() <= 1 {
				panic("no goroutines (main called runtime.Goexit) - deadlock!")
			}
			ts := [2]int64{0, 100000}
			_, _, _ = zsys.Syscall6(sysNanosleep, uintptr(unsafe.Pointer(&ts[0])), 0, 0, 0, 0, 0)
		}
	}
}

// wakeFiber wakes a fiber parked in stateWaitChan (or records a pending wakeup).
func wakeFiber(slot int) {
	if slot < 0 || slot >= capFibers {
		return
	}
	schedLockAcquire()
	woke := false
	if slots[slot].state == stateWaitChan {
		parkWake[slot] = 0
		slots[slot].state = stateReady
		slots[slot].resumeVal = 0
		pushReadyLocked(slot)
		woke = true
	} else {
		parkWake[slot] = 1
	}
	schedLockRelease()
	if woke {
		notifyWork()
	}
}

// Yield cooperatively yields execution to another goroutine or worker thread.
func Yield() {
	if currentSlot() >= 0 {
		_ = contYield(opYield, 0, 0)
		return
	}
	ensureInit()
	if atomic.LoadInt32(&maxProcs) >= 2 && atomic.LoadInt32(&spawnedWorkers) > 0 {
		if atomic.LoadInt32(&readyCountAtom) > 0 {
			notifyWork()
		}
		_, _, _ = zsys.Syscall6(sysSchedYield, 0, 0, 0, 0, 0, 0)
		return
	}
	if !Step(true) {
		ts := [2]int64{0, 100000}
		_, _, _ = zsys.Syscall6(sysNanosleep, uintptr(unsafe.Pointer(&ts[0])), 0, 0, 0, 0, 0)
	}
}

// WaitFD suspends the current fiber (or waits on main) until fd is ready
// for `events` (EPOLLIN / EPOLLOUT) or woken by WakeFD (returns non-zero if closed).
func WaitFD(fd int, events uint32) int {
	ensureInit()
	if currentSlot() >= 0 {
		return int(contYield(opWaitFD, uint64(fd), uint64(events)))
	}
	schedLockAcquire()
	if fd >= 0 && fd < capPollFDs && fdTable[fd].registered {
		if (fdTable[fd].readyEv & events) != 0 {
			fdTable[fd].readyEv &^= events
			schedLockRelease()
			return 0
		}
		mainWaitFD = fd
		mainWaitRes = 0
		atomic.StoreUint32(&mainWaitDoneAt, 0)
		if (events & PollIn) != 0 {
			fdTable[fd].readSlot = -2
		}
		if (events & PollOut) != 0 {
			fdTable[fd].writeSlot = -2
		}
		schedLockRelease()
	} else {
		mainWaitFD = fd
		mainWaitRes = 0
		atomic.StoreUint32(&mainWaitDoneAt, 0)
		if err := epollArm(fd, events, mainWaitTag); err != 0 {
			mainWaitFD = -1
			schedLockRelease()
			return 1
		}
		schedLockRelease()
	}

	for atomic.LoadUint32(&mainWaitDoneAt) == 0 {
		if atomic.LoadInt32(&maxProcs) <= 1 || atomic.LoadInt32(&spawnedWorkers) == 0 {
			if !Step(true) {
				break
			}
		} else if tryPollLock() {
			atomic.StoreUint32(&pollBusy, 1)
			_ = pollEpoll(5)
			atomic.StoreUint32(&pollBusy, 0)
			pollUnlock()
		} else {
			ep := atomic.LoadUint32(&mainWaitEpoch)
			if atomic.LoadUint32(&mainWaitDoneAt) == 0 {
				futexWait(&mainWaitEpoch, ep, 2000000)
			}
		}
	}
	schedLockAcquire()
	mainWaitFD = -1
	res := mainWaitRes
	schedLockRelease()
	return res
}

// WakeFD immediately wakes any fiber (or main) waiting on fd (e.g. on Close()).
func WakeFD(fd int) {
	if atomic.LoadUint32(&initState) != 2 || fd < 0 {
		return
	}
	if epfd >= 0 {
		pollDel(epfd, fd)
	}
	wokeMain := false
	wokeFiber := false
	schedLockAcquire()
	if fd >= 0 && fd < capPollFDs {
		fdTable[fd].registered = false
		fdTable[fd].readSlot = -1
		fdTable[fd].writeSlot = -1
		fdTable[fd].readyEv = 0
	}
	if mainWaitFD == fd {
		mainWaitRes = 1
		mainWaitFD = -1
		atomic.StoreUint32(&mainWaitDoneAt, 1)
		wokeMain = true
	}
	hw := highWater
	if hw > capFibers {
		hw = capFibers
	}
	for i := 0; i < hw; i++ {
		if slots[i].state == stateWaitFD && slots[i].waitFD == fd {
			slots[i].state = stateReady
			slots[i].waitFD = -1
			slots[i].resumeVal = 1
			if waitFDCount > 0 {
				waitFDCount--
			}
			pushReadyLocked(i)
			wokeFiber = true
		}
	}
	schedLockRelease()
	if wokeMain {
		atomic.AddUint32(&mainWaitEpoch, 1)
		futexWake(&mainWaitEpoch, 1)
	}
	if wokeFiber {
		notifyWork()
	}
}
