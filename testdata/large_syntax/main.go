package main

import (
	"errors"
	"fmt"
)

// Box is a generic type with methods on an unnamed receiver type parameter.
type Box[T any] struct{ v T }

func (Box[_]) Kind() string { return "box" }

func (b Box[T]) Get() T { return b.v }

// Ptr constrains P to a pointer to E: the type parameter list starts with `*`.
type Ptr[E any] interface{ *E }

type Holder[P Ptr[E], E any] struct{ p P }

func (h Holder[P, E]) Load() E { return *h.p }

func first[T any](xs []T) T { return xs[0] }

// pick instantiates a generic of this package in a package variable initializer.
var pick = first[uint32]

type pair struct{ a, b int }

func split(s string) (pair, error) {
	if s == "" {
		return pair{}, errors.New("empty")
	}
	return pair{len(s), len(s) * 2}, nil
}

func use(s string) error {
	var p, err = split(s)
	if err != nil {
		return err
	}
	fmt.Println(p.a, p.b)
	return nil
}

func main() {
	var sum uint64
	for _, v := range table {
		sum += uint64(v)
	}
	fmt.Println(len(table), table[2047], table[2048], table[2999], sum)
	fmt.Println(pick(table[2990:]))
	b := Box[int]{v: 7}
	fmt.Println(b.Kind(), b.Get())
	x := 41
	h := Holder[*int, int]{p: &x}
	fmt.Println(h.Load() + 1)
	fmt.Println(use(""), use("abc"))
}
