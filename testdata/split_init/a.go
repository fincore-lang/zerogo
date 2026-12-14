package main

import "fmt"

var calls int

func next(tag string) int {
	calls++
	fmt.Println("init", tag, calls)
	return calls
}

var first = next("first")

func main() {
	fmt.Println("first", first, "second", second, "calls", calls)
}
