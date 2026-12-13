package main

import "fmt"

// Stage 1 negative alias-retention test from VISION.md:
// buffers retained across iterations must NOT be overwritten by a per-iteration region
// and must be honestly rejected by strict --no-heap.
func buffer(n int) []byte {
	return make([]byte, n)
}

func main() {
	var kept []byte
	var prev []byte
	for i := 0; i < 50; i++ {
		b := buffer(1000)
		b[0] = byte(i + 1)
		b[999] = byte(i + 7)
		if i == 0 {
			kept = b
		}
		if kept[0] != 1 || kept[999] != 7 {
			panic("retained buffer from iteration 0 was overwritten")
		}
		if prev != nil && int(prev[0]) != i {
			panic("previous iteration buffer was overwritten")
		}
		prev = b
	}
	fmt.Println(int(kept[0]), int(kept[999]), int(prev[0]))
}
