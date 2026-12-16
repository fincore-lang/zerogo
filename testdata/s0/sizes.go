package main

import "unsafe"

type V[T any] struct{ a, b T }

func size[T any](x T) (int, uintptr, uint8) {
	var z [3]T
	return int(unsafe.Sizeof(x)), unsafe.Sizeof(z) + unsafe.Alignof(x), 250 + uint8(unsafe.Sizeof(V[T]{}))
}

func main() {
	a, b, c := size(int32(1))
	println(a, b, c)
	println(size([2]float32{}))
}
