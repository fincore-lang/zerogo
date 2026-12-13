package main

import "fmt"

// Stage 1 physical region test with early CFG exits (continue, early return, break)
// and zero-initialization verification on every iteration.
func work(limit int) int {
	sum := 0
	for i := 0; i < 500; i++ {
		b := make([]byte, 80000)
		if b[0] != 0 || b[len(b)-1] != 0 {
			panic("stale region byte")
		}
		b[0] = byte(i + 1)
		b[len(b)-1] = byte(i + 3)
		if i%3 == 0 {
			continue
		}
		if i == limit {
			return sum + int(b[0]) + int(b[len(b)-1])
		}
		if i > 450 {
			break
		}
		sum += int(b[0])
	}
	return sum
}

func main() {
	fmt.Println(work(100), work(9999))
}
