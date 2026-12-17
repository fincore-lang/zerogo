package main

import "unsafe"

type rtype struct {
	size       uintptr
	ptrBytes   uintptr
	hash       uint32
	tflag      uint8
	align      uint8
	fieldAlign uint8
	kind       uint8
	equal      unsafe.Pointer
	gcdata     *byte
	str        int32
	ptrToThis  int32
}

type itab struct {
	inter unsafe.Pointer
	typ   *rtype
	hash  uint32
	fun   [1]uintptr
}

type eface struct {
	typ  *rtype
	data unsafe.Pointer
}

type iface struct {
	tab  *itab
	data unsafe.Pointer
}

type point struct {
	x, y int
}

type named struct {
	p    *int
	name string
	n    int
}

type small uint8

func (p point) Sum() int  { return p.x + p.y }
func (p *named) Sum() int { return p.n }

type summer interface{ Sum() int }

func show(x any) {
	e := (*eface)(unsafe.Pointer(&x))
	t := e.typ
	println(t.size, t.ptrBytes, t.hash, t.tflag, t.align, t.fieldAlign, t.kind)
}

func main() {
	println(unsafe.Sizeof(eface{}), unsafe.Sizeof(iface{}), unsafe.Sizeof(rtype{}), unsafe.Sizeof(itab{}))
	println(unsafe.Offsetof(rtype{}.hash), unsafe.Offsetof(rtype{}.tflag), unsafe.Offsetof(rtype{}.kind), unsafe.Offsetof(rtype{}.equal), unsafe.Offsetof(rtype{}.str), unsafe.Offsetof(itab{}.typ), unsafe.Offsetof(itab{}.hash), unsafe.Offsetof(itab{}.fun))
	show(1)
	show(int8(1))
	show(uint16(1))
	show(int64(1))
	show(uintptr(1))
	show("a")
	show(true)
	show(1.5)
	show(float32(1.5))
	show(point{1, 2})
	show(&point{1, 2})
	show(named{})
	show(&named{})
	show(small(3))
	show([]int{1})
	show([3]int{})
	n := 7
	p := &n
	var a any = p
	e := (*eface)(unsafe.Pointer(&a))
	println(uintptr(e.data) == uintptr(unsafe.Pointer(p)))
	var s summer = point{3, 4}
	i := (*iface)(unsafe.Pointer(&s))
	println(i.tab.hash == i.tab.typ.hash, i.tab.typ.size, i.tab.typ.kind, s.Sum())
}
