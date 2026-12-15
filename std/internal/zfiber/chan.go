// Zero-GC thread-safe M:N Go channels (buffered & unbuffered, any element size
// including 0-byte struct{}) built directly over zfiber's M:N scheduler.
package zfiber

import (
	"internal/zsys"
	"sync/atomic"
)

type Chan struct {
	lock           uint32
	elemSize       int
	cap            int
	count          int
	head           int
	tail           int
	closed         bool
	buf            []byte
	unbufHasSender bool
	unbufHasRecv   bool
	unbufPtr       uintptr
	unbufDonePtr   *uint32
	selSendHead    *SelectCase
	selRecvHead    *SelectCase
}

func spinLock(l *uint32) {
	spins := 0
	for !atomic.CompareAndSwapUint32(l, 0, 1) {
		spins++
		if spins >= 64 {
			spins = 0
			_, _, _ = zsys.Syscall6(sysSchedYield, 0, 0, 0, 0, 0, 0)
		}
	}
}

func spinUnlock(l *uint32) {
	atomic.StoreUint32(l, 0)
}

type chanError string

func (e chanError) Error() string { return string(e) }
func (e chanError) RuntimeError() {}

func MakeChan(elemSize int, capacity int) *Chan {
	const maxChanAlloc = 1 << 48
	if capacity < 0 || capacity > maxChanAlloc || (elemSize > 0 && capacity > maxChanAlloc/elemSize) {
		panic(chanError("makechan: size out of range"))
	}
	ch := &Chan{
		elemSize: elemSize,
		cap:      capacity,
	}
	if capacity > 0 && elemSize > 0 {
		ch.buf = make([]byte, capacity*elemSize)
	}
	return ch
}

func ChanLen(ch *Chan) int {
	if ch == nil {
		return 0
	}
	spinLock(&ch.lock)
	n := ch.count
	spinUnlock(&ch.lock)
	return n
}

func ChanCap(ch *Chan) int {
	if ch == nil {
		return 0
	}
	return ch.cap
}

func ChanClose(ch *Chan) {
	if ch == nil {
		panic("close of nil channel")
	}
	spinLock(&ch.lock)
	if ch.closed {
		spinUnlock(&ch.lock)
		panic("close of closed channel")
	}
	ch.closed = true
	if ch.unbufHasSender && ch.unbufDonePtr != nil {
		dp := ch.unbufDonePtr
		ch.unbufHasSender = false
		ch.unbufDonePtr = nil
		atomic.StoreUint32(dp, 2)
	}
	if ch.unbufHasRecv && ch.unbufDonePtr != nil {
		dp := ch.unbufDonePtr
		ch.unbufHasRecv = false
		ch.unbufDonePtr = nil
		atomic.StoreUint32(dp, 2)
	}
	spinUnlock(&ch.lock)
	// Wake any fibers parked in select waiting on this channel
	spinLock(&selLock)
	for ch.selSendHead != nil {
		c := ch.selSendHead
		ts := c.slot
		clearWaitingLocked(ts)
		spinUnlock(&selLock)
		wakeFiber(ts)
		spinLock(&selLock)
	}
	for ch.selRecvHead != nil {
		c := ch.selRecvHead
		ts := c.slot
		clearWaitingLocked(ts)
		spinUnlock(&selLock)
		wakeFiber(ts)
		spinLock(&selLock)
	}
	spinUnlock(&selLock)
}

type SelectCase struct {
	ch     *Chan
	ptr    uintptr
	send   bool
	slot   int
	next   *SelectCase
	chPrev *SelectCase
	chNext *SelectCase
	linked bool
}

var selLock uint32
var waiting []*SelectCase
var chosen []*SelectCase

func unlinkCaseLocked(c *SelectCase) {
	if !c.linked {
		return
	}
	if c.chPrev != nil {
		c.chPrev.chNext = c.chNext
	} else if c.ch != nil {
		if c.send {
			c.ch.selSendHead = c.chNext
		} else {
			c.ch.selRecvHead = c.chNext
		}
	}
	if c.chNext != nil {
		c.chNext.chPrev = c.chPrev
	}
	c.chPrev = nil
	c.chNext = nil
	c.linked = false
}

func clearWaitingLocked(slot int) {
	for x := waiting[slot]; x != nil; {
		nxt := x.next
		unlinkCaseLocked(x)
		x.next = nil
		x = nxt
	}
	waiting[slot] = nil
}

func selectSlot() int {
	if capFibers == 0 {
		ensureInit()
	}
	sl := currentSlot()
	if sl >= 0 {
		return sl
	}
	return capFibers
}

func matchSelect(ch *Chan, ptr uintptr, send bool) bool {
	if ch == nil {
		return false
	}
	self := selectSlot()
	spinLock(&selLock)
	head := ch.selSendHead
	if send {
		head = ch.selRecvHead
	}
	for c := head; c != nil; c = c.chNext {
		if c.slot == self {
			continue
		}
		if ch.elemSize > 0 {
			if send {
				memCopy(c.ptr, ptr, uintptr(ch.elemSize))
			} else {
				memCopy(ptr, c.ptr, uintptr(ch.elemSize))
			}
		}
		targetSlot := c.slot
		chosen[targetSlot] = c
		clearWaitingLocked(targetSlot)
		spinUnlock(&selLock)
		wakeFiber(targetSlot)
		return true
	}
	spinUnlock(&selLock)
	return false
}

func SelectYield() {
	slot := selectSlot()
	if slot < capFibers {
		spinLock(&selLock)
		shouldPark := chosen[slot] == nil && waiting[slot] != nil
		spinUnlock(&selLock)
		if shouldPark {
			Park()
		} else {
			Yield()
		}
	} else {
		Yield()
	}
	spinLock(&selLock)
	clearWaitingLocked(slot)
	spinUnlock(&selLock)
}

func SelectTry(ch *Chan, ptr uintptr, send bool, c *SelectCase) (bool, bool) {
	slot := selectSlot()
	spinLock(&selLock)
	if chosen[slot] != nil {
		if chosen[slot] == c {
			chosen[slot] = nil
			spinUnlock(&selLock)
			return true, true
		}
		spinUnlock(&selLock)
		return false, false
	}
	spinUnlock(&selLock)

	got, ok := false, true
	if send {
		if ch != nil {
			spinLock(&ch.lock)
			isClosed := ch.closed
			spinUnlock(&ch.lock)
			if isClosed {
				spinLock(&selLock)
				clearWaitingLocked(slot)
				spinUnlock(&selLock)
			}
		}
		got = ChanTrySend(ch, ptr)
	} else {
		got, ok = ChanTryRecv(ch, ptr)
	}
	if got {
		spinLock(&selLock)
		clearWaitingLocked(slot)
		spinUnlock(&selLock)
		return true, ok
	}
	if ch != nil && ch.cap == 0 {
		spinLock(&selLock)
		if chosen[slot] == nil {
			unlinkCaseLocked(c)
			c.ch = ch
			c.ptr = ptr
			c.send = send
			c.slot = slot
			c.next = waiting[slot]
			waiting[slot] = c
			// Link at head of ch.selSendHead or ch.selRecvHead in O(1)
			c.chPrev = nil
			if send {
				c.chNext = ch.selSendHead
				if ch.selSendHead != nil {
					ch.selSendHead.chPrev = c
				}
				ch.selSendHead = c
			} else {
				c.chNext = ch.selRecvHead
				if ch.selRecvHead != nil {
					ch.selRecvHead.chPrev = c
				}
				ch.selRecvHead = c
			}
			c.linked = true
		}
		spinUnlock(&selLock)
	}
	return false, false
}

func ChanTrySend(ch *Chan, valPtr uintptr) bool {
	if ch == nil {
		return false
	}
	spinLock(&ch.lock)
	if ch.closed {
		spinUnlock(&ch.lock)
		panic("send on closed channel")
	}
	if ch.cap > 0 {
		if ch.count >= ch.cap {
			spinUnlock(&ch.lock)
			return false
		}
		if ch.elemSize > 0 && valPtr != 0 {
			dst := sliceDataPtr(ch.buf) + uintptr(ch.tail*ch.elemSize)
			memCopy(dst, valPtr, uintptr(ch.elemSize))
		}
		ch.tail++
		if ch.tail >= ch.cap {
			ch.tail = 0
		}
		ch.count++
		spinUnlock(&ch.lock)
		return true
	}
	// Unbuffered channel: rendezvous with a waiting receiver.
	if ch.unbufHasRecv {
		if ch.elemSize > 0 && valPtr != 0 && ch.unbufPtr != 0 {
			memCopy(ch.unbufPtr, valPtr, uintptr(ch.elemSize))
		}
		dp := ch.unbufDonePtr
		ch.unbufHasRecv = false
		ch.unbufDonePtr = nil
		if dp != nil {
			atomic.StoreUint32(dp, 1)
		}
		spinUnlock(&ch.lock)
		return true
	}
	spinUnlock(&ch.lock)
	return matchSelect(ch, valPtr, true)
}

func ChanSend(ch *Chan, valPtr uintptr) {
	if ch == nil {
		for atomic.LoadInt32(&activeCountAtom) > 0 {
			Yield()
		}
		panic("all goroutines are asleep - deadlock!")
	}
	if ch.cap > 0 {
		for {
			if ChanTrySend(ch, valPtr) {
				return
			}
			Yield()
		}
	}
	// Unbuffered rendezvous with per-waiter stack completion flag (race-free under M:N!)
	for {
		if ChanTrySend(ch, valPtr) {
			return
		}
		myDone := currentDonePtr()
		atomic.StoreUint32(myDone, 0)
		registered := false
		spinLock(&ch.lock)
		if ch.closed {
			spinUnlock(&ch.lock)
			panic("send on closed channel")
		}
		if ch.unbufHasRecv {
			if ch.elemSize > 0 && valPtr != 0 && ch.unbufPtr != 0 {
				memCopy(ch.unbufPtr, valPtr, uintptr(ch.elemSize))
			}
			dp := ch.unbufDonePtr
			ch.unbufHasRecv = false
			ch.unbufDonePtr = nil
			if dp != nil {
				atomic.StoreUint32(dp, 1)
			}
			spinUnlock(&ch.lock)
			return
		}
		if !ch.unbufHasSender {
			ch.unbufHasSender = true
			ch.unbufPtr = valPtr
			ch.unbufDonePtr = myDone
			registered = true
		}
		spinUnlock(&ch.lock)
		if registered {
			for {
				st := atomic.LoadUint32(myDone)
				if st == 1 {
					return
				}
				if st == 2 {
					panic("send on closed channel")
				}
				Yield()
			}
		}
		Yield()
	}
}

func ChanTryRecv(ch *Chan, dstPtr uintptr) (bool, bool) {
	if ch == nil {
		return false, false
	}
	spinLock(&ch.lock)
	if ch.cap > 0 && ch.count > 0 {
		if ch.elemSize > 0 && dstPtr != 0 {
			src := sliceDataPtr(ch.buf) + uintptr(ch.head*ch.elemSize)
			memCopy(dstPtr, src, uintptr(ch.elemSize))
		}
		ch.head++
		if ch.head >= ch.cap {
			ch.head = 0
		}
		ch.count--
		spinUnlock(&ch.lock)
		return true, true
	}
	if ch.cap == 0 && !ch.closed && ch.unbufHasSender {
		if ch.elemSize > 0 && dstPtr != 0 && ch.unbufPtr != 0 {
			memCopy(dstPtr, ch.unbufPtr, uintptr(ch.elemSize))
		}
		dp := ch.unbufDonePtr
		ch.unbufHasSender = false
		ch.unbufDonePtr = nil
		if dp != nil {
			atomic.StoreUint32(dp, 1)
		}
		spinUnlock(&ch.lock)
		return true, true
	}
	if ch.closed {
		spinUnlock(&ch.lock)
		if ch.elemSize > 0 && dstPtr != 0 {
			memZero(dstPtr, uintptr(ch.elemSize))
		}
		return true, false
	}
	spinUnlock(&ch.lock)
	if ch.cap == 0 && matchSelect(ch, dstPtr, false) {
		return true, true
	}
	return false, false
}

func ChanRecv(ch *Chan, dstPtr uintptr) bool {
	if ch == nil {
		for atomic.LoadInt32(&activeCountAtom) > 0 {
			Yield()
		}
		panic("all goroutines are asleep - deadlock!")
	}
	for {
		got, ok := ChanTryRecv(ch, dstPtr)
		if got {
			return ok
		}
		if ch.cap == 0 {
			myDone := currentDonePtr()
			atomic.StoreUint32(myDone, 0)
			registered := false
			spinLock(&ch.lock)
			if ch.unbufHasSender {
				if ch.elemSize > 0 && dstPtr != 0 && ch.unbufPtr != 0 {
					memCopy(dstPtr, ch.unbufPtr, uintptr(ch.elemSize))
				}
				dp := ch.unbufDonePtr
				ch.unbufHasSender = false
				ch.unbufDonePtr = nil
				if dp != nil {
					atomic.StoreUint32(dp, 1)
				}
				spinUnlock(&ch.lock)
				return true
			}
			if ch.closed {
				spinUnlock(&ch.lock)
				if ch.elemSize > 0 && dstPtr != 0 {
					memZero(dstPtr, uintptr(ch.elemSize))
				}
				return false
			}
			if !ch.unbufHasRecv {
				ch.unbufHasRecv = true
				ch.unbufPtr = dstPtr
				ch.unbufDonePtr = myDone
				registered = true
			}
			spinUnlock(&ch.lock)
			if registered {
				for {
					st := atomic.LoadUint32(myDone)
					if st == 1 {
						return true
					}
					if st == 2 {
						if ch.elemSize > 0 && dstPtr != 0 {
							memZero(dstPtr, uintptr(ch.elemSize))
						}
						return false
					}
					Yield()
				}
			}
		}
		Yield()
	}
}
