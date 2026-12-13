package main

import "fmt"

// Test A from VISION.md: a buffer returned from a helper and used in a loop.
// Stage 1 lowers this to a loop-scoped physical region (OpRegionEnter/Alloc/Exit)
// with zero residual OpAllocLinear and zero per-iteration mmap syscalls.
func buffer(n int) []byte {
	return make([]byte, n)
}

func main() {
	sum := 0
	for i := 0; i < 100; i++ {
		b := buffer(100000 + i%2)
		if b[0] != 0 || b[len(b)-1] != 0 {
			panic("reused region buffer was not zero-initialized")
		}
		b[0] = 0xAA
		b[len(b)-1] = byte(i)
		sum += int(b[len(b)-1])
	}
	fmt.Println(sum)
}
