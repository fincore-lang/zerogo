// Independent second Go program verifying the stable SysV calling contract
// over FinCore's Linux amd64 M:N std/fiber runtime with per-task stack buffers
// surviving yields and OS-thread migrations.
package main

import (
	"sync/atomic"
	"syscall"
)

var arrived uint64

func Worker(id uint64, yield func()) uint64 {
	const gettid = 186 // Linux amd64
	tid, _, err := syscall.RawSyscall(gettid, 0, 0, 0)
	if err != 0 {
		return 0
	}
	atomic.AddUint64(&arrived, 1)
	for atomic.LoadUint64(&arrived) < 4 {
	}
	for atomic.LoadUint64(&arrived) < 32 {
		yield()
	}
	var buf [32]byte
	for i := 0; i < len(buf); i++ {
		buf[i] = byte((id*7 + uint64(i)*13) & 0xFF)
	}
	var hash uint32 = 2166136261
	for round := 0; round < 16; round++ {
		yield()
		for i := 0; i < len(buf); i++ {
			hash ^= uint32(buf[i])
			hash *= 16777619
			buf[i] ^= byte(round + 1)
		}
	}
	return uint64(tid)<<32 | uint64(hash)
}

func main() {
	arrived = 32
	Worker(0, func() {})
}
