package main

import "unsafe"

type header struct {
	a uint16
	b uint16
	c uint32
}

func bits(f float64) uint64 { return *(*uint64)(unsafe.Pointer(&f)) }

func main() {
	h := header{1, 2, 3}
	p := (*[8]byte)(unsafe.Pointer(&h))
	p[4] = 9
	println(h.c, p[0], p[2], bits(1.5))
	q := (*uint16)(unsafe.Add(unsafe.Pointer(&h), 2))
	*q = 77
	println(h.b, uintptr(unsafe.Pointer(q))-uintptr(unsafe.Pointer(&h)))
	b := []byte("hello")
	s := unsafe.String(&b[0], len(b))
	println(s, len(unsafe.Slice(unsafe.StringData(s), 3)), *unsafe.SliceData(b))
	r := (*uint16)(unsafe.Pointer(uintptr(unsafe.Pointer(&h)) + unsafe.Offsetof(h.b)))
	println(*r, r == q)
}
