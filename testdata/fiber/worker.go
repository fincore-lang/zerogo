package main

import (
	"sync/atomic"
	"syscall"
)

var started uint64

func Worker(id uint64, yield func()) uint64 {
	const gettid = 186 // Linux amd64
	tid, _, err := syscall.RawSyscall(gettid, 0, 0, 0)
	if err != 0 {
		return 0
	}
	atomic.AddUint64(&started, 1)
	// All four workers must run concurrently before any can yield.
	for atomic.LoadUint64(&started) < 4 {
	}
	// Reaching 32 requires the scheduler to suspend and resume Go frames.
	for atomic.LoadUint64(&started) < 32 {
		yield()
	}
	for j := 0; j < 32; j++ {
		id = id*3 + 1
		yield()
	}
	return uint64(tid)<<32 | uint64(uint32(id))
}

func main() {
	started = 32
	Worker(0, func() {})
}
