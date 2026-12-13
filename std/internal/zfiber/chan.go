// Zero-GC cooperative Go channels (buffered & unbuffered, any element size including 0-byte struct{})
// built directly over zfiber's one-shot delimited continuation Yield().
package zfiber

type Chan struct {
	elemSize       int
	cap            int
	count          int
	head           int
	tail           int
	closed         bool
	buf            []byte
	unbufHasSender bool
	unbufHasRecv   bool
	unbufDone      bool
	unbufPtr       uintptr
}

func MakeChan(elemSize int, capacity int) *Chan {
	if capacity < 0 {
		panic("makechan: size out of range")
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
	return ch.count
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
	if ch.closed {
		panic("close of closed channel")
	}
	ch.closed = true
}

type SelectCase struct {
	ch   *Chan
	ptr  uintptr
	send bool
	next *SelectCase
}

var waiting [maxFibers + 1]*SelectCase
var chosen [maxFibers + 1]*SelectCase

func selectSlot() int {
	if inFiber {
		return curSlot
	}
	return maxFibers
}

func matchSelect(ch *Chan, ptr uintptr, send bool) bool {
	self := selectSlot()
	for i := 0; i <= maxFibers; i++ {
		if i == self {
			continue
		}
		for c := waiting[i]; c != nil; c = c.next {
			if c.ch != ch || c.send == send {
				continue
			}
			if ch.elemSize > 0 {
				if send {
					memCopy(c.ptr, ptr, uintptr(ch.elemSize))
				} else {
					memCopy(ptr, c.ptr, uintptr(ch.elemSize))
				}
			}
			chosen[i] = c
			waiting[i] = nil
			return true
		}
	}
	return false
}

func SelectYield() {
	slot := selectSlot()
	Yield()
	waiting[slot] = nil
}

func SelectTry(ch *Chan, ptr uintptr, send bool, c *SelectCase) (bool, bool) {
	slot := selectSlot()
	if chosen[slot] != nil {
		if chosen[slot] == c {
			chosen[slot] = nil
			return true, true
		}
		return false, false
	}
	got, ok := false, true
	if send {
		if ch != nil && ch.closed {
			waiting[slot] = nil
		}
		got = ChanTrySend(ch, ptr)
	} else {
		got, ok = ChanTryRecv(ch, ptr)
	}
	if got {
		waiting[slot] = nil
		return true, ok
	}
	if ch != nil && ch.cap == 0 {
		c.ch = ch
		c.ptr = ptr
		c.send = send
		c.next = waiting[slot]
		waiting[slot] = c
	}
	return false, false
}

func ChanTrySend(ch *Chan, valPtr uintptr) bool {
	if ch == nil {
		return false
	}
	if ch.closed {
		panic("send on closed channel")
	}
	if ch.cap > 0 {
		if ch.count >= ch.cap {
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
		return true
	}
	// Unbuffered channel: rendezvous with a waiting receiver.
	if ch.unbufHasRecv {
		if ch.elemSize > 0 && valPtr != 0 && ch.unbufPtr != 0 {
			memCopy(ch.unbufPtr, valPtr, uintptr(ch.elemSize))
		}
		ch.unbufHasRecv = false
		ch.unbufDone = true
		return true
	}
	return matchSelect(ch, valPtr, true)
}

func ChanSend(ch *Chan, valPtr uintptr) {
	if ch == nil {
		for activeCount > 0 {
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
	// Unbuffered rendezvous
	for {
		if ch.closed {
			panic("send on closed channel")
		}
		if ChanTrySend(ch, valPtr) {
			return
		}
		if !ch.unbufHasSender {
			ch.unbufHasSender = true
			ch.unbufPtr = valPtr
			ch.unbufDone = false
			for !ch.unbufDone {
				if ch.closed {
					ch.unbufHasSender = false
					panic("send on closed channel")
				}
				Yield()
			}
			return
		}
		Yield()
	}
}

func ChanTryRecv(ch *Chan, dstPtr uintptr) (bool, bool) {
	if ch == nil {
		return false, false
	}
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
		return true, true
	}
	if ch.cap == 0 && !ch.closed && ch.unbufHasSender {
		if ch.elemSize > 0 && dstPtr != 0 && ch.unbufPtr != 0 {
			memCopy(dstPtr, ch.unbufPtr, uintptr(ch.elemSize))
		}
		ch.unbufHasSender = false
		ch.unbufDone = true
		return true, true
	}
	if ch.closed {
		if ch.elemSize > 0 && dstPtr != 0 {
			memZero(dstPtr, uintptr(ch.elemSize))
		}
		return true, false
	}
	if ch.cap == 0 && matchSelect(ch, dstPtr, false) {
		return true, true
	}
	return false, false
}

func ChanRecv(ch *Chan, dstPtr uintptr) bool {
	if ch == nil {
		for activeCount > 0 {
			Yield()
		}
		panic("all goroutines are asleep - deadlock!")
	}
	for {
		got, ok := ChanTryRecv(ch, dstPtr)
		if got {
			return ok
		}
		if ch.cap == 0 && !ch.unbufHasRecv {
			ch.unbufHasRecv = true
			ch.unbufPtr = dstPtr
			ch.unbufDone = false
			for !ch.unbufDone {
				if ch.closed {
					ch.unbufHasRecv = false
					if ch.elemSize > 0 && dstPtr != 0 {
						memZero(dstPtr, uintptr(ch.elemSize))
					}
					return false
				}
				Yield()
			}
			return true
		}
		Yield()
	}
}
