package main

import (
	"fmt"
	"syscall"
	"unsafe"
)

func main() {
	fmt.Println(syscall.SYS_UNLINKAT, syscall.SYS_READLINKAT, syscall.SYS_EPOLL_CREATE1, syscall.O_CLOEXEC, syscall.EPOLLIN)
	fmt.Println(int(syscall.EINTR), int(syscall.SIGTERM))
	fmt.Println(unsafe.Sizeof(syscall.Stat_t{}), unsafe.Sizeof(syscall.Timespec{}), unsafe.Sizeof(syscall.Cmsghdr{}))
}
