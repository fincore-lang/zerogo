package main

import (
	"fmt"
	"unsafe"
)

type P[T any] struct{ p *T }
type V[T any] struct {
	n int
	v [2]T
}

func fixed[T any](x T) uintptr {
	const a = unsafe.Sizeof(&x) + unsafe.Sizeof(P[T]{}) + unsafe.Sizeof([]T{})
	var arr [unsafe.Sizeof(P[T]{})]byte
	return a + uintptr(len(arr))
}

func moving[T any](x T) (r [6]uint8) {
	y := x
	var z [3]T
	r[0] = 255 + uint8(unsafe.Sizeof(x))
	r[1] = 255 + uint8(unsafe.Sizeof(y))
	r[2] = 255 + uint8(unsafe.Sizeof(z))
	r[3] = 255 + uint8(unsafe.Sizeof(V[T]{}))
	p := &z
	_ = p
	r[4] = 255 + uint8(unsafe.Sizeof(*&x))
	r[5] = 255 + uint8(unsafe.Alignof(x))
	return
}

func main() {
	fmt.Println(fixed(int32(1)), fixed([9]int64{}))
	a := moving(int32(1))
	b := moving([9]int64{})
	for i := range a {
		fmt.Println(a[i], b[i])
	}
}
