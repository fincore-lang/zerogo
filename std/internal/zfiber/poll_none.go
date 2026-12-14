// Readiness polling on targets without Linux epoll (baremetal and wasip1):
// there is no epoll fd, so no event ever becomes ready.

//go:build !linux

package zfiber

const (
	PollIn  uint32 = 1
	PollOut uint32 = 4
)

func pollCreate() int { return -1 }

func pollAdd(pfd int, fd int, events uint32, tag uint64) uintptr { return 9 } // EBADF

func pollArm(pfd int, fd int, events uint32, tag uint64) uintptr { return 9 } // EBADF

func pollDel(pfd int, fd int) {}

func pollWait(pfd int, tags []uint64, evs []uint32, timeoutMs int) int { return 0 }

func PollProbe(pfd int, fd int) uintptr { return 1 } // EPERM: not pollable
