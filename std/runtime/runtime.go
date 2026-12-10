// ZeroGo zero-GC `runtime` package overlay (Go 1.27 API).
package runtime

const (
	GOOS     = "linux"
	GOARCH   = "amd64"
	Compiler = "zerogo"
)

func Version() string { return "go1.27.5" }

func NumCPU() int { return 1 }

func GOMAXPROCS(n int) int { return 1 }

func NumGoroutine() int { return 1 }

func GC() {}

func Gosched() {}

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
	Function string
	File     string
	Line     int
}

type Frames struct{}

func CallersFrames(callers []uintptr) *Frames { return &Frames{} }

func (ci *Frames) Next() (frame Frame, more bool) { return Frame{}, false }

type MemStats struct {
	Alloc      uint64
	TotalAlloc uint64
	Sys        uint64
	NumGC      uint32
}

func ReadMemStats(m *MemStats) {}

type Error interface {
	error
	RuntimeError()
}
