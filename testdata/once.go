package main

import (
	"fmt"
	"sync"
)

var n int

func count()       { n++ }
func fail()        { n++; panic("failure") }
func try(f func()) { defer func() { fmt.Println("recover", recover() != nil) }(); f() }
func main() {
	var o sync.Once
	o.Do(count)
	o.Do(count)
	fmt.Println(n)
	var p sync.Once
	try(func() { p.Do(fail) })
	p.Do(count)
	fmt.Println(n)
	f := sync.OnceFunc(count)
	f()
	f()
	fmt.Println(n)
	g := sync.OnceFunc(fail)
	try(g)
	try(g)
	fmt.Println(n)
	h := sync.OnceValue(func() int { n++; return n })
	fmt.Println(h(), h())
	pair := sync.OnceValues(func() (int, int) { n++; return n, n * 2 })
	a, b := pair()
	c, d := pair()
	fmt.Println(a, b, c, d)
	delayed()
}
func printPair(i int, label string) { fmt.Println(i, label) }
func delayed() {
	for i := 0; i < 3; i++ {
		defer printPair(i, "saved")
	}
	defer func() { fmt.Println("last") }()
}
