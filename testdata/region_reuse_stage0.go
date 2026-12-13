package main

// Test A from VISION.md: a buffer returned from a helper and used in a loop.
// Stage 0 requires strict --no-heap to reject this until physical region reuse
// eliminates the residual OpAllocLinear in Stage 1.
func buffer(n int) []byte {
	return make([]byte, n)
}

func main() {
	sum := 0
	for i := 0; i < 100; i++ {
		b := buffer(100000 + i%2)
		b[len(b)-1] = byte(i)
		sum += int(b[len(b)-1])
	}
	println(sum)
}
