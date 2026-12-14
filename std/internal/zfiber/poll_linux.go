// Readiness polling with Linux epoll.

//go:build linux

package zfiber

import (
	"internal/runtime/syscall/linux"
	"unsafe"
)

// PollIn and PollOut are the readiness events for WaitFD.
const (
	PollIn  uint32 = linux.EPOLLIN
	PollOut uint32 = linux.EPOLLOUT
)

func pollCreate() int {
	fd, errno := linux.EpollCreate1(linux.EPOLL_CLOEXEC)
	if errno != 0 {
		return -1
	}
	return int(fd)
}

func pollAdd(pfd int, fd int, events uint32, tag uint64) uintptr {
	var ev linux.EpollEvent
	ev.Events = events
	*(*uint64)(unsafe.Pointer(&ev.Data[0])) = tag
	return linux.EpollCtl(int32(pfd), linux.EPOLL_CTL_ADD, int32(fd), &ev)
}

// pollArm registers fd once for events (EPOLLONESHOT), or re-arms it.
// Try EPOLL_CTL_MOD first: after the first wait on a socket, every subsequent
// re-arm hits MOD in 1 syscall instead of failing ADD with EEXIST first.
func pollArm(pfd int, fd int, events uint32, tag uint64) uintptr {
	var ev linux.EpollEvent
	ev.Events = events | 0x40000000 // EPOLLONESHOT
	*(*uint64)(unsafe.Pointer(&ev.Data[0])) = tag
	errno := linux.EpollCtl(int32(pfd), linux.EPOLL_CTL_MOD, int32(fd), &ev)
	if errno == 2 { // ENOENT: not registered yet
		errno = linux.EpollCtl(int32(pfd), linux.EPOLL_CTL_ADD, int32(fd), &ev)
	}
	return errno
}

func pollDel(pfd int, fd int) {
	_ = linux.EpollCtl(int32(pfd), linux.EPOLL_CTL_DEL, int32(fd), nil)
}

// pollWait waits up to timeoutMs and stores the tag of each ready fd.
func pollWait(pfd int, tags []uint64, timeoutMs int) int {
	var evBuf [32]linux.EpollEvent
	n, errno := linux.EpollWait(int32(pfd), evBuf[:], 32, int32(timeoutMs))
	if errno != 0 || n <= 0 {
		return 0
	}
	cnt := 0
	for i := int32(0); i < n && cnt < len(tags); i++ {
		tags[cnt] = *(*uint64)(unsafe.Pointer(&evBuf[i].Data[0]))
		cnt++
	}
	return cnt
}

// PollProbe reports whether fd can be polled (0) or the error number.
func PollProbe(pfd int, fd int) uintptr {
	errno := pollAdd(pfd, fd, linux.EPOLLIN|linux.EPOLLOUT|linux.EPOLLRDHUP|linux.EPOLLET, 0)
	if errno != 0 && errno != 17 { // EEXIST
		return errno
	}
	pollDel(pfd, fd)
	return 0
}
