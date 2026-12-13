// Stage 5 Language & ABI Semantics Parity Test:
// Verifies unsafe.Sizeof/Alignof/Offsetof, interior field pointers, named types,
// untyped high-precision constant arithmetic, and deterministic init ordering vs Go 1.27.5.
package main

import (
	"fmt"
	"unsafe"
)

type Empty struct{}

type Packed struct {
	A byte
	B int16
	C int32
	D int64
	E byte
}

type Nested struct {
	Tag   uint8
	Inner Packed
	Tail  [3]uint16
}

type MyInt int64

func (m MyInt) Scale(k int64) MyInt { return m * MyInt(k) }

// Untyped high-precision constant arithmetic (exceeds 64-bit intermediate!)
const (
	BigConst   = (1 << 100) / (1 << 90) // == 1024
	RatioConst = (1000000000000000000000 / 1000000000000000000) + 7 // == 1007
)

var initOrder [3]int
var initIdx int

func init() {
	initOrder[initIdx] = 10
	initIdx++
}

func init() {
	initOrder[initIdx] = 20
	initIdx++
}

func mutateInterior(p *int64, delta int64) {
	*p += delta
}

func main() {
	var e Empty
	var pk Packed
	var ns Nested
	var s string
	var sl []byte
	var anyV any

	fmt.Println("sizes:",
		unsafe.Sizeof(e),
		unsafe.Sizeof(pk),
		unsafe.Sizeof(ns),
		unsafe.Sizeof(s),
		unsafe.Sizeof(sl),
		unsafe.Sizeof(anyV),
	)
	fmt.Println("aligns:",
		unsafe.Alignof(e),
		unsafe.Alignof(pk),
		unsafe.Alignof(ns),
		unsafe.Alignof(s),
	)
	fmt.Println("offsets:",
		unsafe.Offsetof(pk.A),
		unsafe.Offsetof(pk.B),
		unsafe.Offsetof(pk.C),
		unsafe.Offsetof(pk.D),
		unsafe.Offsetof(pk.E),
		unsafe.Offsetof(ns.Inner),
		unsafe.Offsetof(ns.Tail),
	)

	// Interior field pointer mutation through nested struct
	ns.Inner.D = 40
	mutateInterior(&ns.Inner.D, 2)
	ns.Tail[1] = 77
	fmt.Println("interior:", ns.Inner.D, ns.Tail[1])

	// Named type method & high-precision untyped constants
	m := MyInt(11).Scale(3)
	fmt.Println("named_consts:", int64(m), int(BigConst), int(RatioConst))
	fmt.Println("init_order:", initOrder[0], initOrder[1], initIdx)
}
