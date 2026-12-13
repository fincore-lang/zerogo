package main

import "fmt"

func sumSquares(n int) int {
	var buf [32]int
	if n > len(buf) {
		n = len(buf)
	}
	total := 0
	for i := 0; i < n; i++ {
		buf[i] = (i + 1) * (i + 1)
		total += buf[i]
	}
	return total
}

func main() {
	fmt.Println("zero-heap:", sumSquares(16), sumSquares(32))
}
