package main

import (
	"fmt"
	"unsafe"
)

const base = 1.5 + 2.25i
const component = imag(base)

type Sample complex64

func show(z complex128)              { fmt.Println(int(real(z)*100), int(imag(z)*100)) }
func mul(a, b complex128) complex128 { return a * b }
func main() {
	z := complex(3.0, 4.0)
	w := 1 - 2i
	show(z)
	show(w)
	show(base)
	fmt.Println(int(component*100), int(imag(8i)), int(imag(10i)), int(imag(0x10i)), int(imag(0x1.8p+2i)))
	var single float32 = 1.5
	sample := Sample(complex(single, 2))
	show(complex128(2*sample + 3i))
	show(z + w)
	show(z - w)
	show(mul(z, w))
	show(z / w)
	show(-z)
	fmt.Println(z == w, z != w, z == complex(3, 4), w == 1-2i)
	x, y := float32(2.5), float32(-3)
	q := complex(x, y)
	fmt.Println(unsafe.Sizeof(q), unsafe.Sizeof(z), int(real(q)*10), int(imag(q)))
	show(complex128(q))
	q += 2i
	q *= 1 + 1i
	show(complex128(q))
	var r complex64 = 2 + 3i
	r /= 1 - 1i
	show(complex128(r))
	v := []complex128{z, w, 3i}
	show(v[1])
	show(v[2])
}
