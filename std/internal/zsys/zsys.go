// Package zsys is the system interface of the ZeroGo runtime on every target.
//
// System calls use the Linux x86-64 numbers and argument order. Each fCodegen
// backend translates them for its platform: Linux uses them directly, Windows
// maps them onto kernel32, and targets without an operating system implement
// the few calls the runtime needs (clock, sleep, exit, console write).
package zsys

// Syscall6 performs system call num and returns the result, a second result
// register and the error number (0 on success).
func Syscall6(num, a1, a2, a3, a4, a5, a6 uintptr) (r1, r2, errno uintptr)
