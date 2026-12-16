// ZeroGo zero-GC `runtime` package overlay (Go 1.27 API).
package runtime

import (
	"internal/abi"
	"internal/goarch"
	"internal/goos"
	"internal/zsys"
	"internal/unsafeheader"
	"internal/zfiber"
	"sync/atomic"
	"unsafe"
)

const (
	GOOS     string = goos.GOOS
	GOARCH   string = goarch.GOARCH
	Compiler        = "zerogo"
)

func Version() string { return "go1.27.5" }

func GOROOT() string { return "" }

func NumCPU() int { return zfiber.NumCPU() }

func GOMAXPROCS(n int) int { return zfiber.GOMAXPROCS(n) }

func NumGoroutine() int { return zfiber.NumGoroutine() }

func GC() {}

func Gosched() { zfiber.Yield() }

func zgoGoexitUnwind()

func Goexit() {
	zgoGoexitUnwind()
	zfiber.Goexit()
}

func LockOSThread() {}

func UnlockOSThread() {}

func KeepAlive(x any) {}

func SetFinalizer(obj any, finalizer any) {}

func Caller(skip int) (pc uintptr, file string, line int, ok bool) {
	return 0, "", 0, false
}

func Callers(skip int, pc []uintptr) int {
	return 0
}

type Frame struct {
	PC       uintptr
	Func     *Func
	Function string
	File     string
	Line     int
	Entry    uintptr
}

type Frames struct{}

func CallersFrames(callers []uintptr) *Frames { return &Frames{} }

func (ci *Frames) Next() (frame Frame, more bool) { return Frame{}, false }

// MemStats has the fields of Go's runtime.MemStats. ZeroGo has no garbage
// collector, so ReadMemStats leaves every field zero.
type MemStats struct {
	Alloc uint64
	TotalAlloc uint64
	Sys uint64
	Lookups uint64
	Mallocs uint64
	Frees uint64
	HeapAlloc uint64
	HeapSys uint64
	HeapIdle uint64
	HeapInuse uint64
	HeapReleased uint64
	HeapObjects uint64
	StackInuse uint64
	StackSys uint64
	MSpanInuse uint64
	MSpanSys uint64
	MCacheInuse uint64
	MCacheSys uint64
	BuckHashSys uint64
	GCSys uint64
	OtherSys uint64
	NextGC uint64
	LastGC uint64
	PauseTotalNs uint64
	PauseNs [256]uint64
	PauseEnd [256]uint64
	NumGC uint32
	NumForcedGC uint32
	GCCPUFraction float64
	EnableGC bool
	DebugGC bool
	BySize [61]struct {
		Size uint32
		Mallocs uint64
		Frees uint64
	}
}

func ReadMemStats(m *MemStats) {}

type Error interface {
	error
	RuntimeError()
}

type errorString string

func (e errorString) RuntimeError() {}
func (e errorString) Error() string { return "runtime error: " + string(e) }

type plainError string

func (e plainError) RuntimeError() {}
func (e plainError) Error() string { return string(e) }

func itoaRuntime(v int) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	var u uint64
	if neg {
		u = uint64(-v)
	} else {
		u = uint64(v)
	}
	var buf [24]byte
	i := len(buf)
	for u > 0 {
		i--
		buf[i] = byte('0' + u%10)
		u /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func panicDivide() {
	panic(errorString("integer divide by zero"))
}

func panicMakeSliceLen() {
	panic(plainError("makeslice: len out of range"))
}

func panicMakeSliceCap() {
	panic(plainError("makeslice: cap out of range"))
}

func panicSliceConvert(slLen int, arrLen int) {
	panic(errorString("cannot convert slice with length " + itoaRuntime(slLen) + " to array or pointer to array with length " + itoaRuntime(arrLen)))
}

func panicNilDeref() {
	panic(errorString("invalid memory address or nil pointer dereference"))
}

func panicIndexOutOfRange() {
	panic(errorString("index out of range"))
}

func panicIndexOutOfRangeIdx(idx int, length int) {
	panic(errorString("index out of range [" + itoaRuntime(idx) + "] with length " + itoaRuntime(length)))
}

// Stack writes no traceback: ZeroGo has no runtime PC table yet (see Caller).
func Stack(buf []byte, all bool) int { return 0 }

type funcTabEntry struct {
	entry uintptr
	name  string
}

var __zgo_functab []funcTabEntry

type Func struct {
	entry uintptr
	name  string
}

func FuncForPC(pc uintptr) *Func {
	if pc == 0 || len(__zgo_functab) == 0 {
		return nil
	}
	var best *funcTabEntry
	for i := range __zgo_functab {
		e := &__zgo_functab[i]
		if e.entry == pc {
			return &Func{entry: e.entry, name: e.name}
		}
		if e.entry <= pc && (best == nil || e.entry > best.entry) {
			best = e
		}
	}
	if best != nil {
		return &Func{entry: best.entry, name: best.name}
	}
	return nil
}

func (f *Func) Name() string {
	if f == nil {
		return ""
	}
	return f.name
}

func (f *Func) Entry() uintptr {
	if f == nil {
		return 0
	}
	return f.entry
}

func (f *Func) FileLine(pc uintptr) (file string, line int) { return "", 0 }
func Breakpoint()                                            {}

var fipsIndicator uint8

//go:linkname fips140_fatal crypto/internal/fips140.fatal
func fips140_fatal(s string) {
	panic(s)
}

//go:linkname fips140_getIndicator crypto/internal/fips140.getIndicator
func fips140_getIndicator() uint8 {
	return fipsIndicator
}

//go:linkname fips140_setIndicator crypto/internal/fips140.setIndicator
func fips140_setIndicator(v uint8) {
	fipsIndicator = v
}

//go:linkname godebug_setUpdate internal/godebug.setUpdate
func godebug_setUpdate(update func(string, string)) {}

//go:linkname godebug_registerMetric internal/godebug.registerMetric
func godebug_registerMetric(name string, read func() uint64) {}

//go:linkname godebug_setNewIncNonDefault internal/godebug.setNewIncNonDefault
func godebug_setNewIncNonDefault(newIncNonDefault func(string) func()) {}

func write(fd uintptr, p unsafe.Pointer, n int32) int32 {
	if n > 0 && p != nil {
		print(unsafe.String((*byte)(p), n))
	}
	return n
}

var randState uint64 = 0x9e3779b97f4a7c15

func randn(n uint32) uint32 {
	if n <= 1 {
		return 0
	}
	for {
		old := atomic.LoadUint64(&randState)
		x := old
		x ^= x << 13
		x ^= x >> 7
		x ^= x << 17
		if atomic.CompareAndSwapUint64(&randState, old, x) {
			return uint32(x % uint64(n))
		}
	}
}

func semAcquire(s *uint32) {
	for {
		v := atomic.LoadUint32(s)
		if v > 0 {
			if atomic.CompareAndSwapUint32(s, v, v-1) {
				return
			}
			continue
		}
		zfiber.Yield()
	}
}

func semRelease(s *uint32) {
	atomic.AddUint32(s, 1)
}

//go:linkname sync_runtime_Semacquire sync.runtime_Semacquire
func sync_runtime_Semacquire(s *uint32) { semAcquire(s) }

//go:linkname sync_runtime_SemacquireWaitGroup sync.runtime_SemacquireWaitGroup
func sync_runtime_SemacquireWaitGroup(s *uint32, synctestDurable bool) { semAcquire(s) }

//go:linkname sync_runtime_SemacquireRWMutexR sync.runtime_SemacquireRWMutexR
func sync_runtime_SemacquireRWMutexR(s *uint32, lifo bool, skipframes int) { semAcquire(s) }

//go:linkname sync_runtime_SemacquireRWMutex sync.runtime_SemacquireRWMutex
func sync_runtime_SemacquireRWMutex(s *uint32, lifo bool, skipframes int) { semAcquire(s) }

//go:linkname sync_runtime_Semrelease sync.runtime_Semrelease
func sync_runtime_Semrelease(s *uint32, handoff bool, skipframes int) { semRelease(s) }

//go:linkname sync_throw sync.throw
func sync_throw(s string) { panic(s) }

//go:linkname sync_fatal sync.fatal
func sync_fatal(s string) { panic(s) }

type notifyList struct {
	wait   uint32
	notify uint32
	lock   uintptr
	head   unsafe.Pointer
	tail   unsafe.Pointer
}

//go:linkname sync_runtime_notifyListAdd sync.runtime_notifyListAdd
func sync_runtime_notifyListAdd(l *notifyList) uint32 {
	return atomic.AddUint32(&l.wait, 1) - 1
}

//go:linkname sync_runtime_notifyListWait sync.runtime_notifyListWait
func sync_runtime_notifyListWait(l *notifyList, t uint32) {
	for int32(atomic.LoadUint32(&l.notify)-t) <= 0 {
		zfiber.Yield()
	}
}

//go:linkname sync_runtime_notifyListNotifyOne sync.runtime_notifyListNotifyOne
func sync_runtime_notifyListNotifyOne(l *notifyList) {
	for {
		n := atomic.LoadUint32(&l.notify)
		w := atomic.LoadUint32(&l.wait)
		if n == w {
			return
		}
		if atomic.CompareAndSwapUint32(&l.notify, n, n+1) {
			return
		}
	}
}

//go:linkname sync_runtime_notifyListNotifyAll sync.runtime_notifyListNotifyAll
func sync_runtime_notifyListNotifyAll(l *notifyList) {
	atomic.StoreUint32(&l.notify, atomic.LoadUint32(&l.wait))
}

//go:linkname sync_runtime_notifyListCheck sync.runtime_notifyListCheck
func sync_runtime_notifyListCheck(size uintptr) {}

//go:linkname isync_runtime_SemacquireMutex internal/sync.runtime_SemacquireMutex
func isync_runtime_SemacquireMutex(s *uint32, lifo bool, skipframes int) { semAcquire(s) }

//go:linkname isync_runtime_Semrelease internal/sync.runtime_Semrelease
func isync_runtime_Semrelease(s *uint32, handoff bool, skipframes int) { semRelease(s) }

//go:linkname isync_runtime_canSpin internal/sync.runtime_canSpin
func isync_runtime_canSpin(i int) bool { return false }

//go:linkname isync_runtime_doSpin internal/sync.runtime_doSpin
func isync_runtime_doSpin() {}

var monoTick int64

//go:linkname isync_runtime_nanotime internal/sync.runtime_nanotime
func isync_runtime_nanotime() int64 {
	monoTick += 1000
	return monoTick
}

//go:linkname isync_throw internal/sync.throw
func isync_throw(s string) { panic(s) }

//go:linkname isync_fatal internal/sync.fatal
func isync_fatal(s string) { panic(s) }

//go:linkname synctest_IsInBubble internal/synctest.IsInBubble
func synctest_IsInBubble() bool { return false }

//go:linkname synctest_associate internal/synctest.associate
func synctest_associate(p unsafe.Pointer) int { return 0 }

//go:linkname synctest_disassociate internal/synctest.disassociate
func synctest_disassociate(p unsafe.Pointer) {}

//go:linkname synctest_isAssociated internal/synctest.isAssociated
func synctest_isAssociated(p unsafe.Pointer) bool { return false }

var zeroBase uint64
var emptyAbiName = [2]byte{0, 0}
var reflectOffs [4096]unsafe.Pointer
var reflectOffCnt int32 = 1
var staticUint64Table [256]uint64
var staticUint64Init bool

//go:linkname reflect_addReflectOff reflect.addReflectOff
func reflect_addReflectOff(ptr unsafe.Pointer) int32 {
	if reflectOffCnt >= 4096 {
		return 0
	}
	id := reflectOffCnt
	reflectOffs[id] = ptr
	reflectOffCnt++
	return int32(0x40000000) | id
}

//go:linkname reflect_resolveNameOff reflect.resolveNameOff
func reflect_resolveNameOff(ptrInModule unsafe.Pointer, off int32) unsafe.Pointer {
	if off == 0 {
		return unsafe.Pointer(&emptyAbiName[0])
	}
	if off >= 0x40000000 {
		id := off & 0x3fffffff
		if id > 0 && id < reflectOffCnt {
			return reflectOffs[id]
		}
		return unsafe.Pointer(&emptyAbiName[0])
	}
	return unsafe.Pointer(uintptr(ptrInModule) + uintptr(int64(off)))
}

//go:linkname reflect_resolveTypeOff reflect.resolveTypeOff
func reflect_resolveTypeOff(rtype unsafe.Pointer, off int32) unsafe.Pointer {
	if off == 0 {
		return nil
	}
	if off >= 0x40000000 {
		id := off & 0x3fffffff
		if id > 0 && id < reflectOffCnt {
			return reflectOffs[id]
		}
		return nil
	}
	return unsafe.Pointer(uintptr(rtype) + uintptr(int64(off)))
}

//go:linkname reflect_resolveTextOff reflect.resolveTextOff
func reflect_resolveTextOff(rtype unsafe.Pointer, off int32) unsafe.Pointer {
	if off == 0 {
		return nil
	}
	if off >= 0x40000000 {
		id := off & 0x3fffffff
		if id > 0 && id < reflectOffCnt {
			return reflectOffs[id]
		}
		return nil
	}
	return *(*unsafe.Pointer)(unsafe.Pointer(uintptr(rtype) + uintptr(int64(off))))
}

//go:linkname reflect_compiledTypelinks reflect.compiledTypelinks
func reflect_compiledTypelinks() ([]*abi.Type, [][]*abi.Type) {
	return nil, nil
}

//go:linkname reflect_getStaticuint64s reflect.getStaticuint64s
func reflect_getStaticuint64s() *[256]uint64 {
	if !staticUint64Init {
		for i := 0; i < 256; i++ {
			staticUint64Table[i] = uint64(i)
		}
		staticUint64Init = true
	}
	return &staticUint64Table
}

//go:linkname reflect_memmove reflect.memmove
func reflect_memmove(dst, src unsafe.Pointer, size uintptr) {
	if size == 0 || dst == src {
		return
	}
	d := unsafe.Slice((*byte)(dst), int(size))
	s := unsafe.Slice((*byte)(src), int(size))
	copy(d, s)
}

//go:linkname reflect_typedmemmove reflect.typedmemmove
func reflect_typedmemmove(t *abi.Type, dst, src unsafe.Pointer) {
	if t != nil {
		reflect_memmove(dst, src, t.Size_)
	}
}

//go:linkname reflect_typedmemclr reflect.typedmemclr
func reflect_typedmemclr(t *abi.Type, ptr unsafe.Pointer) {
	if t == nil || t.Size_ == 0 || ptr == nil {
		return
	}
	b := unsafe.Slice((*byte)(ptr), int(t.Size_))
	clear(b)
}

//go:linkname reflect_typedmemclrpartial reflect.typedmemclrpartial
func reflect_typedmemclrpartial(t *abi.Type, ptr unsafe.Pointer, off, size uintptr) {
	if size == 0 || ptr == nil {
		return
	}
	p := unsafe.Pointer(uintptr(ptr) + off)
	b := unsafe.Slice((*byte)(p), int(size))
	clear(b)
}

//go:linkname reflect_typedarrayclear reflect.typedarrayclear
func reflect_typedarrayclear(elemType *abi.Type, ptr unsafe.Pointer, n int) {
	if elemType == nil || n <= 0 || elemType.Size_ == 0 || ptr == nil {
		return
	}
	b := unsafe.Slice((*byte)(ptr), int(elemType.Size_)*n)
	clear(b)
}

//go:linkname reflect_typedslicecopy reflect.typedslicecopy
func reflect_typedslicecopy(t *abi.Type, dst, src unsafeheader.Slice) int {
	n := dst.Len
	if src.Len < n {
		n = src.Len
	}
	if n <= 0 || t == nil || t.Size_ == 0 {
		return n
	}
	reflect_memmove(dst.Data, src.Data, uintptr(n)*t.Size_)
	return n
}

//go:linkname reflect_unsafe_New reflect.unsafe_New
func reflect_unsafe_New(t *abi.Type) unsafe.Pointer {
	if t == nil || t.Size_ == 0 {
		return unsafe.Pointer(&zeroBase)
	}
	b := make([]byte, int(t.Size_))
	return unsafe.Pointer(&b[0])
}

//go:linkname reflect_unsafe_NewArray reflect.unsafe_NewArray
func reflect_unsafe_NewArray(t *abi.Type, n int) unsafe.Pointer {
	if t == nil || n <= 0 || t.Size_ == 0 {
		return unsafe.Pointer(&zeroBase)
	}
	b := make([]byte, int(t.Size_)*n)
	return unsafe.Pointer(&b[0])
}

//go:linkname reflect_growslice reflect.growslice
func reflect_growslice(t *abi.Type, old unsafeheader.Slice, num int) unsafeheader.Slice {
	newLen := old.Len + num
	newCap := old.Cap * 2
	if newCap < newLen {
		newCap = newLen
	}
	if newCap < 4 {
		newCap = 4
	}
	var ptr unsafe.Pointer
	if t == nil || t.Size_ == 0 {
		ptr = unsafe.Pointer(&zeroBase)
	} else {
		b := make([]byte, int(t.Size_)*newCap)
		ptr = unsafe.Pointer(&b[0])
		if old.Len > 0 && old.Data != nil {
			reflect_memmove(ptr, old.Data, uintptr(old.Len)*t.Size_)
		}
	}
	return unsafeheader.Slice{Data: ptr, Len: old.Len, Cap: newCap}
}

//go:linkname reflect_verifyNotInHeapPtr reflect.verifyNotInHeapPtr
func reflect_verifyNotInHeapPtr(p uintptr) bool { return true }

//go:linkname reflect_typehash reflect.typehash
func reflect_typehash(t *abi.Type, p unsafe.Pointer, h uintptr) uintptr {
	if t == nil || p == nil || t.Size_ == 0 {
		return h
	}
	b := unsafe.Slice((*byte)(p), int(t.Size_))
	for i := 0; i < len(b); i++ {
		h ^= uintptr(b[i])
		h *= 1099511628211
	}
	return h
}

//go:linkname reflectlite_resolveNameOff internal/reflectlite.resolveNameOff
func reflectlite_resolveNameOff(ptrInModule unsafe.Pointer, off int32) unsafe.Pointer {
	return reflect_resolveNameOff(ptrInModule, off)
}

//go:linkname reflectlite_resolveTypeOff internal/reflectlite.resolveTypeOff
func reflectlite_resolveTypeOff(rtype unsafe.Pointer, off int32) unsafe.Pointer {
	return reflect_resolveTypeOff(rtype, off)
}

//go:linkname reflectlite_unsafe_New internal/reflectlite.unsafe_New
func reflectlite_unsafe_New(t *abi.Type) unsafe.Pointer {
	return reflect_unsafe_New(t)
}

//go:linkname reflectlite_typedmemmove internal/reflectlite.typedmemmove
func reflectlite_typedmemmove(t *abi.Type, dst, src unsafe.Pointer) {
	reflect_typedmemmove(t, dst, src)
}

type zgoMapHeader struct {
	entries unsafe.Pointer
	cap     int64
	count   int64
}

type zgoMapEntry struct {
	state int64
	key0  int64
	key1  int64
	val   int64
}

type zgoMapIter struct {
	key   unsafe.Pointer
	elem  unsafe.Pointer
	typ   *abi.MapType
	m     *zgoMapHeader
	index uint64
}

func zgoMapStrHash(s string) int64 {
	h := int64(2166136261)
	for i := 0; i < len(s); i++ {
		h = (h ^ int64(s[i])) * 16777619
	}
	return h
}

func zgoMapIntHash(k int64) int64 {
	return int64((uint64(k) * 0x45D9F3B) >> 16)
}

func zgoMapEntryAt(entries unsafe.Pointer, idx int64) *zgoMapEntry {
	return (*zgoMapEntry)(unsafe.Pointer(uintptr(entries) + uintptr(idx)*32))
}

func zgoMapReadScalar(p unsafe.Pointer, sz uintptr) int64 {
	if p == nil {
		return 0
	}
	if sz == 1 {
		return int64(*(*uint8)(p))
	}
	if sz == 2 {
		return int64(*(*uint16)(p))
	}
	if sz == 4 {
		return int64(*(*uint32)(p))
	}
	return *(*int64)(p)
}

func zgoMapGrow(h *zgoMapHeader, isStr bool) {
	oldEnt := h.entries
	oldCap := h.cap
	newCap := oldCap * 2
	if newCap < 32 {
		newCap = 32
	}
	buf := make([]byte, int(newCap*32))
	newEnt := unsafe.Pointer(&buf[0])
	mask := newCap - 1
	for i := int64(0); i < oldCap; i++ {
		e := zgoMapEntryAt(oldEnt, i)
		if e.state != 1 {
			continue
		}
		var hv int64
		if isStr {
			s := *(*string)(unsafe.Pointer(&e.key0))
			hv = zgoMapStrHash(s)
		} else {
			hv = zgoMapIntHash(e.key0)
		}
		idx := hv & mask
		for p := int64(0); p < newCap; p++ {
			ne := zgoMapEntryAt(newEnt, idx)
			if ne.state == 0 {
				*ne = *e
				break
			}
			idx = (idx + 1) & mask
		}
	}
	h.entries = newEnt
	h.cap = newCap
}

//go:linkname maps_clone maps.clone
func maps_clone(m any) any {
	raw := *(*[2]uintptr)(unsafe.Pointer(&m))
	if raw[1] == 0 {
		return m
	}
	src := (*zgoMapHeader)(unsafe.Pointer(raw[1]))
	capN := src.cap
	if capN < 32 {
		capN = 32
	}
	buf := make([]byte, int(capN*32))
	dstEnt := unsafe.Pointer(&buf[0])
	if src.entries != nil && src.cap > 0 {
		reflect_memmove(dstEnt, src.entries, uintptr(src.cap*32))
	}
	dst := &zgoMapHeader{entries: dstEnt, cap: capN, count: src.count}
	var out any
	*(*[2]uintptr)(unsafe.Pointer(&out)) = [2]uintptr{raw[0], uintptr(unsafe.Pointer(dst))}
	return out
}

//go:linkname reflect_mapIterStart reflect.mapIterStart
func reflect_mapIterStart(t *abi.MapType, m unsafe.Pointer, it *zgoMapIter) {
	it.typ = t
	it.m = (*zgoMapHeader)(m)
	it.index = 0
	it.key = nil
	it.elem = nil
	reflect_mapIterNext(it)
}

//go:linkname reflect_mapIterNext reflect.mapIterNext
func reflect_mapIterNext(it *zgoMapIter) {
	it.key = nil
	it.elem = nil
	if it.m == nil || it.m.entries == nil || it.m.cap <= 0 {
		return
	}
	for int64(it.index) < it.m.cap {
		e := zgoMapEntryAt(it.m.entries, int64(it.index))
		it.index++
		if e.state == 1 {
			it.key = unsafe.Pointer(&e.key0)
			if it.typ != nil && it.typ.Elem != nil && it.typ.Elem.Size_ > 8 {
				it.elem = unsafe.Pointer(uintptr(e.val))
			} else {
				it.elem = unsafe.Pointer(&e.val)
			}
			return
		}
	}
}

//go:linkname reflect_maplen reflect.maplen
func reflect_maplen(m unsafe.Pointer) int {
	if m == nil {
		return 0
	}
	return int((*zgoMapHeader)(m).count)
}

//go:linkname reflectlite_maplen internal/reflectlite.maplen
func reflectlite_maplen(m unsafe.Pointer) int {
	return reflect_maplen(m)
}

//go:linkname reflect_makemap reflect.makemap
func reflect_makemap(t *abi.MapType, hint int) unsafe.Pointer {
	capN := int64(32)
	for capN < int64(hint)*2 {
		capN *= 2
	}
	buf := make([]byte, int(capN*32))
	h := &zgoMapHeader{entries: unsafe.Pointer(&buf[0]), cap: capN, count: 0}
	return unsafe.Pointer(h)
}

func zgoMapElemPtr(t *abi.MapType, e *zgoMapEntry) unsafe.Pointer {
	if t != nil && t.Elem != nil && t.Elem.Size_ > 8 {
		return unsafe.Pointer(uintptr(e.val))
	}
	return unsafe.Pointer(&e.val)
}

func zgoMapStoreElem(t *abi.MapType, e *zgoMapEntry, val unsafe.Pointer) {
	if t != nil && t.Elem != nil && t.Elem.Size_ > 8 {
		buf := make([]byte, int(t.Elem.Size_))
		p := unsafe.Pointer(&buf[0])
		if val != nil {
			reflect_memmove(p, val, t.Elem.Size_)
		}
		e.val = int64(uintptr(p))
		return
	}
	var sz uintptr = 8
	if t != nil && t.Elem != nil {
		sz = t.Elem.Size_
	}
	e.val = zgoMapReadScalar(val, sz)
}

//go:linkname reflect_mapaccess_faststr reflect.mapaccess_faststr
func reflect_mapaccess_faststr(t *abi.MapType, m unsafe.Pointer, key string) unsafe.Pointer {
	if m == nil {
		return nil
	}
	h := (*zgoMapHeader)(m)
	if h.entries == nil || h.cap <= 0 {
		return nil
	}
	mask := h.cap - 1
	idx := zgoMapStrHash(key) & mask
	for p := int64(0); p < h.cap; p++ {
		e := zgoMapEntryAt(h.entries, idx)
		if e.state == 0 {
			return nil
		}
		if e.state == 1 {
			ek := *(*string)(unsafe.Pointer(&e.key0))
			if ek == key {
				return zgoMapElemPtr(t, e)
			}
		}
		idx = (idx + 1) & mask
	}
	return nil
}

//go:linkname reflect_mapaccess reflect.mapaccess
func reflect_mapaccess(t *abi.MapType, m unsafe.Pointer, key unsafe.Pointer) unsafe.Pointer {
	if m == nil || key == nil {
		return nil
	}
	if t != nil && t.Key != nil && t.Key.Kind() == abi.String {
		return reflect_mapaccess_faststr(t, m, *(*string)(key))
	}
	h := (*zgoMapHeader)(m)
	if h.entries == nil || h.cap <= 0 {
		return nil
	}
	var ksz uintptr = 8
	if t != nil && t.Key != nil {
		ksz = t.Key.Size_
	}
	kv := zgoMapReadScalar(key, ksz)
	mask := h.cap - 1
	idx := zgoMapIntHash(kv) & mask
	for p := int64(0); p < h.cap; p++ {
		e := zgoMapEntryAt(h.entries, idx)
		if e.state == 0 {
			return nil
		}
		if e.state == 1 && e.key0 == kv {
			return zgoMapElemPtr(t, e)
		}
		idx = (idx + 1) & mask
	}
	return nil
}

//go:linkname reflect_mapassign_faststr0 reflect.mapassign_faststr0
func reflect_mapassign_faststr0(t *abi.MapType, m unsafe.Pointer, key string, val unsafe.Pointer) {
	if m == nil {
		return
	}
	h := (*zgoMapHeader)(m)
	if (h.count+1)*2 > h.cap {
		zgoMapGrow(h, true)
	}
	mask := h.cap - 1
	idx := zgoMapStrHash(key) & mask
	firstTomb := int64(-1)
	for p := int64(0); p < h.cap; p++ {
		e := zgoMapEntryAt(h.entries, idx)
		if e.state == 0 {
			dst := e
			if firstTomb >= 0 {
				dst = zgoMapEntryAt(h.entries, firstTomb)
			}
			dst.state = 1
			*(*string)(unsafe.Pointer(&dst.key0)) = key
			zgoMapStoreElem(t, dst, val)
			h.count++
			return
		}
		if e.state == 1 {
			ek := *(*string)(unsafe.Pointer(&e.key0))
			if ek == key {
				zgoMapStoreElem(t, e, val)
				return
			}
		} else if firstTomb < 0 {
			firstTomb = idx
		}
		idx = (idx + 1) & mask
	}
}

//go:linkname reflect_mapassign0 reflect.mapassign0
func reflect_mapassign0(t *abi.MapType, m unsafe.Pointer, key, val unsafe.Pointer) {
	if m == nil || key == nil {
		return
	}
	if t != nil && t.Key != nil && t.Key.Kind() == abi.String {
		reflect_mapassign_faststr0(t, m, *(*string)(key), val)
		return
	}
	h := (*zgoMapHeader)(m)
	if (h.count+1)*2 > h.cap {
		zgoMapGrow(h, false)
	}
	var ksz uintptr = 8
	if t != nil && t.Key != nil {
		ksz = t.Key.Size_
	}
	kv := zgoMapReadScalar(key, ksz)
	mask := h.cap - 1
	idx := zgoMapIntHash(kv) & mask
	firstTomb := int64(-1)
	for p := int64(0); p < h.cap; p++ {
		e := zgoMapEntryAt(h.entries, idx)
		if e.state == 0 {
			dst := e
			if firstTomb >= 0 {
				dst = zgoMapEntryAt(h.entries, firstTomb)
			}
			dst.state = 1
			dst.key0 = kv
			dst.key1 = 0
			zgoMapStoreElem(t, dst, val)
			h.count++
			return
		}
		if e.state == 1 && e.key0 == kv {
			zgoMapStoreElem(t, e, val)
			return
		}
		if e.state == 2 && firstTomb < 0 {
			firstTomb = idx
		}
		idx = (idx + 1) & mask
	}
}

//go:linkname reflect_mapdelete_faststr reflect.mapdelete_faststr
func reflect_mapdelete_faststr(t *abi.MapType, m unsafe.Pointer, key string) {
	if m == nil {
		return
	}
	h := (*zgoMapHeader)(m)
	if h.entries == nil || h.cap <= 0 {
		return
	}
	mask := h.cap - 1
	idx := zgoMapStrHash(key) & mask
	for p := int64(0); p < h.cap; p++ {
		e := zgoMapEntryAt(h.entries, idx)
		if e.state == 0 {
			return
		}
		if e.state == 1 {
			ek := *(*string)(unsafe.Pointer(&e.key0))
			if ek == key {
				e.state = 2
				h.count--
				return
			}
		}
		idx = (idx + 1) & mask
	}
}

//go:linkname reflect_mapdelete reflect.mapdelete
func reflect_mapdelete(t *abi.MapType, m unsafe.Pointer, key unsafe.Pointer) {
	if m == nil || key == nil {
		return
	}
	if t != nil && t.Key != nil && t.Key.Kind() == abi.String {
		reflect_mapdelete_faststr(t, m, *(*string)(key))
		return
	}
	h := (*zgoMapHeader)(m)
	if h.entries == nil || h.cap <= 0 {
		return
	}
	var ksz uintptr = 8
	if t != nil && t.Key != nil {
		ksz = t.Key.Size_
	}
	kv := zgoMapReadScalar(key, ksz)
	mask := h.cap - 1
	idx := zgoMapIntHash(kv) & mask
	for p := int64(0); p < h.cap; p++ {
		e := zgoMapEntryAt(h.entries, idx)
		if e.state == 0 {
			return
		}
		if e.state == 1 && e.key0 == kv {
			e.state = 2
			h.count--
			return
		}
		idx = (idx + 1) & mask
	}
}

//go:linkname reflect_mapclear reflect.mapclear
func reflect_mapclear(t *abi.MapType, m unsafe.Pointer) {
	if m == nil {
		return
	}
	h := (*zgoMapHeader)(m)
	if h.entries != nil && h.cap > 0 {
		b := unsafe.Slice((*byte)(h.entries), int(h.cap*32))
		clear(b)
	}
	h.count = 0
}

// --- Upstream `time` package runtime hooks ---

type zgoTimer struct {
	c         unsafe.Pointer
	initTimer bool
	stopped   bool
	fired     bool
	when      int64
	period    int64
	f         func(any, uintptr, int64)
	arg       any
}

// Compiler intrinsics lowered by golower/expr.fc.
func procArgs() (argc int, argv uintptr, envp uintptr) { return 0, 0, 0 }
func cstrAt(arrPtr uintptr, idx int) (s string, ok bool) { return "", false }

//go:linkname time_runtimeNano time.runtimeNano
func time_runtimeNano() int64 {
	var ts [2]int64
	_, _, e := zsys.Syscall6(228, 1, uintptr(unsafe.Pointer(&ts[0])), 0, 0, 0, 0) // CLOCK_MONOTONIC
	if e == 0 {
		return ts[0]*1000000000 + ts[1]
	}
	_, _, _ = zsys.Syscall6(228, 0, uintptr(unsafe.Pointer(&ts[0])), 0, 0, 0, 0) // CLOCK_REALTIME
	return ts[0]*1000000000 + ts[1]
}

//go:linkname time_now time.now
func time_now() (sec int64, nsec int32, mono int64) {
	var ts [2]int64
	_, _, _ = zsys.Syscall6(228, 0, uintptr(unsafe.Pointer(&ts[0])), 0, 0, 0, 0) // CLOCK_REALTIME
	return ts[0], int32(ts[1]), time_runtimeNano()
}

//go:linkname time_runtimeNow time.runtimeNow
func time_runtimeNow() (sec int64, nsec int32, mono int64) {
	return time_now()
}

//go:linkname time_runtimeIsBubbled time.runtimeIsBubbled
func time_runtimeIsBubbled() bool {
	return false
}

//go:linkname time_Sleep time.Sleep
func time_Sleep(d int64) {
	if d <= 0 {
		return
	}
	ts := [2]int64{d / 1000000000, d % 1000000000}
	_, _, _ = zsys.Syscall6(35, uintptr(unsafe.Pointer(&ts[0])), 0, 0, 0, 0, 0) // SYS_NANOSLEEP
}

func zgoRunTimer(t *zgoTimer) {
	for {
		for !t.stopped && time_runtimeNano() < t.when {
			zfiber.Yield()
		}
		if t.stopped {
			return
		}
		if t.f != nil {
			t.f(t.arg, 0, 0)
		}
		if t.period <= 0 {
			t.fired = true
			return
		}
		t.when += t.period
	}
}

//go:linkname time_newTimer time.newTimer
func time_newTimer(when, period int64, f func(any, uintptr, int64), arg any, cp unsafe.Pointer) unsafe.Pointer {
	t := &zgoTimer{
		c:         cp,
		initTimer: true,
		when:      when,
		period:    period,
		f:         f,
		arg:       arg,
	}
	go func() {
		zgoRunTimer(t)
	}()
	return unsafe.Pointer(t)
}

//go:linkname time_stopTimer time.stopTimer
func time_stopTimer(p unsafe.Pointer) bool {
	if p == nil {
		return false
	}
	t := (*zgoTimer)(p)
	if t.stopped || t.fired {
		return false
	}
	t.stopped = true
	return true
}

//go:linkname time_resetTimer time.resetTimer
func time_resetTimer(p unsafe.Pointer, when, period int64) bool {
	if p == nil {
		return false
	}
	t := (*zgoTimer)(p)
	wasActive := !t.stopped && !t.fired
	t.when = when
	t.period = period
	if !wasActive {
		t.stopped = false
		t.fired = false
		go func() {
			zgoRunTimer(t)
		}()
	}
	return wasActive
}

// --- Upstream `internal/syscall/unix`, `weak`, `unique`, `internal/sync` runtime hooks ---

//go:linkname unix_vgetrandom internal/syscall/unix.vgetrandom
func unix_vgetrandom(p []byte, flags uint32) (ret int, supported bool) {
	return 0, false
}

var zgoRandState uint64

//go:linkname runtime_rand runtime.rand
func runtime_rand() uint64 {
	x := zgoRandState
	if x == 0 {
		x = uint64(time_runtimeNano()) ^ 0x9e3779b97f4a7c15
		if x == 0 {
			x = 0x243f6a8885a308d3
		}
	}
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	zgoRandState = x
	return x
}

//go:linkname weak_registerWeakPointer weak.runtime_registerWeakPointer
func weak_registerWeakPointer(ptr unsafe.Pointer) unsafe.Pointer {
	return ptr
}

//go:linkname weak_makeStrongFromWeak weak.runtime_makeStrongFromWeak
func weak_makeStrongFromWeak(ptr unsafe.Pointer) unsafe.Pointer {
	return ptr
}

type Cleanup struct{}

func (c Cleanup) Stop() {}

func AddCleanup[T, S any](ptr *T, cleanup func(S), arg S) Cleanup {
	return Cleanup{}
}

func zgoABIHash(t *abi.Type, key unsafe.Pointer, seed uintptr) uintptr {
	if t == nil || key == nil {
		return seed
	}
	h := uint64(seed) ^ 14695981039346656037
	k := t.Kind()
	if k == abi.String {
		s := *(*string)(key)
		for i := 0; i < len(s); i++ {
			h ^= uint64(s[i])
			h *= 1099511628211
		}
		return uintptr(h)
	}
	if k == abi.Struct {
		st := (*abi.StructType)(unsafe.Pointer(t))
		for i := 0; i < len(st.Fields); i++ {
			f := st.Fields[i]
			h = uint64(zgoABIHash(f.Typ, unsafe.Add(key, f.Offset), uintptr(h)))
		}
		return uintptr(h)
	}
	if k == abi.Array {
		at := (*abi.ArrayType)(unsafe.Pointer(t))
		if at.Elem != nil {
			for i := uintptr(0); i < at.Len; i++ {
				h = uint64(zgoABIHash(at.Elem, unsafe.Add(key, i*at.Elem.Size_), uintptr(h)))
			}
		}
		return uintptr(h)
	}
	if k == abi.Interface {
		tag := *(*uint64)(key)
		h ^= tag
		h *= 1099511628211
		return uintptr(h)
	}
	if t.Size_ == 8 {
		h ^= *(*uint64)(key)
		h *= 1099511628211
		return uintptr(h)
	}
	b := unsafe.Slice((*byte)(key), int(t.Size_))
	for i := 0; i < len(b); i++ {
		h ^= uint64(b[i])
		h *= 1099511628211
	}
	return uintptr(h)
}

func zgoABIEqual(t *abi.Type, a, b unsafe.Pointer) bool {
	if a == b {
		return true
	}
	if t == nil || a == nil || b == nil {
		return false
	}
	k := t.Kind()
	if k == abi.String {
		return *(*string)(a) == *(*string)(b)
	}
	if k == abi.Interface {
		return *(*any)(a) == *(*any)(b)
	}
	if k == abi.Struct {
		st := (*abi.StructType)(unsafe.Pointer(t))
		for i := 0; i < len(st.Fields); i++ {
			f := st.Fields[i]
			if !zgoABIEqual(f.Typ, unsafe.Add(a, f.Offset), unsafe.Add(b, f.Offset)) {
				return false
			}
		}
		return true
	}
	if k == abi.Array {
		at := (*abi.ArrayType)(unsafe.Pointer(t))
		if at.Elem != nil {
			for i := uintptr(0); i < at.Len; i++ {
				off := i * at.Elem.Size_
				if !zgoABIEqual(at.Elem, unsafe.Add(a, off), unsafe.Add(b, off)) {
					return false
				}
			}
		}
		return true
	}
	sa := unsafe.Slice((*byte)(a), int(t.Size_))
	sb := unsafe.Slice((*byte)(b), int(t.Size_))
	for i := 0; i < len(sa); i++ {
		if sa[i] != sb[i] {
			return false
		}
	}
	return true
}

// --- Upstream `syscall`, `os`, and `internal/poll` runtime hooks ---

//go:linkname runtime_nanotime runtime.nanotime
func runtime_nanotime() int64 {
	return time_runtimeNano()
}

//go:linkname os_runtime_args os.runtime_args
func os_runtime_args() []string {
	argc, argv, _ := procArgs()
	if argc <= 0 || argv == 0 {
		return nil
	}
	out := make([]string, 0, argc)
	for i := 0; i < argc; i++ {
		s, ok := cstrAt(argv, i)
		if !ok {
			break
		}
		out = append(out, s)
	}
	return out
}

//go:linkname os_runtime_beforeExit os.runtime_beforeExit
func os_runtime_beforeExit(exitCode int) {}

//go:linkname os_ignoreSIGSYS os.ignoreSIGSYS
func os_ignoreSIGSYS() {}

//go:linkname os_restoreSIGSYS os.restoreSIGSYS
func os_restoreSIGSYS() {}

//go:linkname syscall_runtime_envs syscall.runtime_envs
func syscall_runtime_envs() []string {
	_, _, envp := procArgs()
	if envp == 0 {
		return nil
	}
	var out []string
	for i := 0; ; i++ {
		s, ok := cstrAt(envp, i)
		if !ok {
			break
		}
		out = append(out, s)
	}
	return out
}

//go:linkname syscall_Getpagesize syscall.Getpagesize
func syscall_Getpagesize() int { return 4096 }

//go:linkname syscall_Exit syscall.Exit
func syscall_Exit(code int) {
	_, _, _ = zsys.Syscall6(231, uintptr(code), 0, 0, 0, 0, 0) // SYS_EXIT_GROUP
}

//go:linkname syscall_runtimeSetenv syscall.runtimeSetenv
func syscall_runtimeSetenv(k, v string) {}

//go:linkname syscall_runtimeUnsetenv syscall.runtimeUnsetenv
func syscall_runtimeUnsetenv(k string) {}

//go:linkname syscall_runtimeClearenv syscall.runtimeClearenv
func syscall_runtimeClearenv(env map[string]int) {}

//go:linkname syscall_runtime_BeforeFork syscall.runtime_BeforeFork
func syscall_runtime_BeforeFork() {}

//go:linkname syscall_runtime_AfterFork syscall.runtime_AfterFork
func syscall_runtime_AfterFork() {}

//go:linkname syscall_runtime_AfterForkInChild syscall.runtime_AfterForkInChild
func syscall_runtime_AfterForkInChild() {}

//go:linkname syscall_runtime_BeforeExec syscall.runtime_BeforeExec
func syscall_runtime_BeforeExec() {}

//go:linkname syscall_runtime_AfterExec syscall.runtime_AfterExec
func syscall_runtime_AfterExec() {}

//go:linkname syscall_entersyscall runtime.entersyscall
func syscall_entersyscall() {}

//go:linkname syscall_exitsyscall runtime.exitsyscall
func syscall_exitsyscall() {}

//go:linkname syscall_hasWaitingReaders syscall.hasWaitingReaders
func syscall_hasWaitingReaders(rw unsafe.Pointer) bool { return false }

//go:linkname syscall_rawSyscallNoError syscall.rawSyscallNoError
func syscall_rawSyscallNoError(trap, a1, a2, a3 uintptr) (r1, r2 uintptr) {
	r1, r2, _ = zsys.Syscall6(trap, a1, a2, a3, 0, 0, 0)
	return r1, r2
}

// The assembly of Go leaves nothing on the stack while the child runs, because a child of
// CLONE_VM and CLONE_VFORK uses the stack of its parent. This function has a frame there, and
// the child would write over it. So the child gets its own copy of the memory instead.
//
//go:linkname syscall_rawVforkSyscall syscall.rawVforkSyscall
func syscall_rawVforkSyscall(trap, a1, a2, a3 uintptr) (r1 uintptr, err uintptr) {
	const shared = 0x4100 // CLONE_VFORK | CLONE_VM
	if trap == 435 {      // SYS_CLONE3: the flags are the first field of the structure
		*(*uint64)(unsafe.Pointer(a1)) &^= shared
	} else {
		a1 &^= shared
	}
	r1, _, err = zsys.Syscall6(trap, a1, a2, a3, 0, 0, 0)
	return r1, err
}

//go:linkname syscall_doAllThreadsSyscall syscall.runtime_doAllThreadsSyscall
func syscall_doAllThreadsSyscall(trap, a1, a2, a3, a4, a5, a6 uintptr) (r1, r2, err uintptr) {
	return zsys.Syscall6(trap, a1, a2, a3, a4, a5, a6)
}

//go:linkname syscall_gettimeofday syscall.gettimeofday
func syscall_gettimeofday(tv unsafe.Pointer) uintptr {
	_, _, err := zsys.Syscall6(96, uintptr(tv), 0, 0, 0, 0, 0) // SYS_GETTIMEOFDAY
	return err
}

type zgoPollDesc struct {
	fd      int
	closing bool
	rd      int64
	wd      int64
}

//go:linkname poll_runtime_pollServerInit internal/poll.runtime_pollServerInit
func poll_runtime_pollServerInit() {
	_ = zfiber.EpollFD()
}

//go:linkname poll_runtime_pollOpen internal/poll.runtime_pollOpen
func poll_runtime_pollOpen(fd uintptr) (uintptr, int) {
	epfd := zfiber.EpollFD()
	if epfd < 0 {
		return 0, 1 // EPERM -> not pollable (regular file)
	}
	if errno := zfiber.PollProbe(epfd, int(fd)); errno != 0 {
		return 0, int(errno)
	}
	pd := &zgoPollDesc{fd: int(fd)}
	return uintptr(unsafe.Pointer(pd)), 0
}

//go:linkname poll_runtime_pollClose internal/poll.runtime_pollClose
func poll_runtime_pollClose(ctx uintptr) {
	if ctx == 0 {
		return
	}
	pd := (*zgoPollDesc)(unsafe.Pointer(ctx))
	pd.closing = true
	zfiber.WakeFD(pd.fd)
}

//go:linkname poll_runtime_pollReset internal/poll.runtime_pollReset
func poll_runtime_pollReset(ctx uintptr, mode int) int {
	if ctx == 0 {
		return 0
	}
	pd := (*zgoPollDesc)(unsafe.Pointer(ctx))
	if pd.closing {
		return 1 // pollErrClosing
	}
	if mode == 'r' && pd.rd < 0 {
		return 2 // pollErrTimeout
	}
	if mode == 'w' && pd.wd < 0 {
		return 2 // pollErrTimeout
	}
	return 0
}

//go:linkname poll_runtime_pollWait internal/poll.runtime_pollWait
func poll_runtime_pollWait(ctx uintptr, mode int) int {
	if ctx == 0 {
		return 3 // pollErrNotPollable
	}
	pd := (*zgoPollDesc)(unsafe.Pointer(ctx))
	if pd.closing {
		return 1
	}
	var ev uint32 = zfiber.PollIn
	if mode == 'w' {
		ev = zfiber.PollOut
	}
	if zfiber.WaitFD(pd.fd, ev) != 0 {
		return 1
	}
	if pd.closing {
		return 1
	}
	return 0
}

//go:linkname poll_runtime_pollWaitCanceled internal/poll.runtime_pollWaitCanceled
func poll_runtime_pollWaitCanceled(ctx uintptr, mode int) {}

//go:linkname poll_runtime_pollSetDeadline internal/poll.runtime_pollSetDeadline
func poll_runtime_pollSetDeadline(ctx uintptr, d int64, mode int) {
	if ctx == 0 {
		return
	}
	pd := (*zgoPollDesc)(unsafe.Pointer(ctx))
	if mode == 'r' || mode == 'r'+'w' {
		pd.rd = d
	}
	if mode == 'w' || mode == 'r'+'w' {
		pd.wd = d
	}
	if d < 0 {
		zfiber.WakeFD(pd.fd)
	}
}

//go:linkname poll_runtime_pollUnblock internal/poll.runtime_pollUnblock
func poll_runtime_pollUnblock(ctx uintptr) {
	if ctx == 0 {
		return
	}
	pd := (*zgoPollDesc)(unsafe.Pointer(ctx))
	pd.closing = true
	zfiber.WakeFD(pd.fd)
}

//go:linkname poll_runtime_isPollServerDescriptor internal/poll.runtime_isPollServerDescriptor
func poll_runtime_isPollServerDescriptor(fd uintptr) bool {
	return int(fd) == zfiber.EpollFD()
}

var staticuint64s [256]uint64

func getStaticuint64s() *[256]uint64 {
	if staticuint64s[1] == 0 {
		for i := 0; i < 256; i++ {
			staticuint64s[i] = uint64(i)
		}
	}
	return &staticuint64s
}

type TypeAssertionError struct {
	concrete      string
	asserted      string
	missingMethod string
}

func (*TypeAssertionError) RuntimeError() {}

func (e *TypeAssertionError) Error() string {
	if e.concrete == "" {
		return "interface conversion: interface {} is nil, not " + e.asserted
	}
	if e.missingMethod == "" {
		msg := "interface conversion: interface {} is " + e.concrete + ", not " + e.asserted
		if e.concrete == e.asserted {
			msg += " (types from different scopes)"
		}
		return msg
	}
	return "interface conversion: " + e.concrete + " is not " + e.asserted + ": missing method " + e.missingMethod
}

func panicTypeAssert(concrete, asserted, missingMethod string) {
	panic(&TypeAssertionError{concrete: concrete, asserted: asserted, missingMethod: missingMethod})
}
