package main

import (
	"fmt"
	"sync"
)

type Box struct{ V int }

var (
	o1, o2 sync.Once
	last   *Box
)

func makeBox() {
	last = &Box{V: 1}
}

type Svc struct {
	once sync.Once
	box  *Box
}

func (s *Svc) get(v int) *Box {
	s.once.Do(func() {
		s.box = &Box{V: v}
	})
	return s.box
}

func main() {
	o1.Do(makeBox)
	p1 := last
	p1.V = 11
	o2.Do(makeBox)
	p2 := last
	p2.V = 22

	a := &Svc{}
	b := &Svc{}
	q1 := a.get(33)
	q2 := b.get(44)
	fmt.Println(p1.V, p2.V, p1 != p2, q1.V, q2.V, q1 != q2)
}
