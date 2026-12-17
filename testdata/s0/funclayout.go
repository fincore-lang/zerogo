package main

import "unsafe"

type pair struct {
	a, b int
}

func (p pair) Sum() int   { return p.a + p.b }
func (p *pair) Bump() int { p.a++; return p.a }

func top(x int) int { return x + 1 }

// word reads the address of the funcval behind a function value.
func word(p unsafe.Pointer) unsafe.Pointer { return *(*unsafe.Pointer)(p) }

func main() {
	f := top
	g := top
	pf := word(unsafe.Pointer(&f))
	pg := word(unsafe.Pointer(&g))
	r := f(1)
	println(unsafe.Sizeof(f), pf == pg, *(*uintptr)(pf) != 0, r)

	// Captured by value: the values follow the code word in the order of their first use.
	x := 40
	s := "abc"
	h := func() int { return x + len(s) }
	ph := (*struct {
		fn uintptr
		x  int
		s  string
	})(word(unsafe.Pointer(&h)))
	hv := h()
	println(ph.fn != 0, ph.x, ph.s, hv)

	// Captured by reference: the closure has the address of the variable.
	n := 5
	inc := func() int { n++; return n }
	pi := (*struct {
		fn uintptr
		n  *int
	})(word(unsafe.Pointer(&inc)))
	before := *pi.n
	same := pi.n == &n
	got := inc()
	println(before, same, got, n, *pi.n)

	// A method value keeps a copy of the receiver; with a pointer receiver, the address.
	v := pair{3, 4}
	sum := v.Sum
	v.a = 100
	pv := (*struct {
		fn uintptr
		r  pair
	})(word(unsafe.Pointer(&sum)))
	sv := sum()
	println(pv.r.a, pv.r.b, sv)
	bump := v.Bump
	pb := (*struct {
		fn uintptr
		r  *pair
	})(word(unsafe.Pointer(&bump)))
	at := pb.r == &v
	b := bump()
	println(at, b, v.a)
}
