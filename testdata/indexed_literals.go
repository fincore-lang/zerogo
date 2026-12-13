package main

import "fmt"

func main() {
	const start = 5
	s := []uint8{start: 9, 10, 1: 2, 3}
	a := [...]uint8{start: 9, 10, 1: 2, 3}
	fmt.Println(len(s), cap(s), len(a))
	for i := 0; i < len(s); i++ {
		fmt.Println(s[i], a[i])
	}
}
