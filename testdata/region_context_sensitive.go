package main

import "fmt"

// Stage 2 compositional context-sensitive summary test:
// Within ONE function, two loops call the same constructor `buffer(n)`:
//   - Loop 1 passes `b` to read-only helper `sumEnds(b)` and discards it -> promoted to `buffer$reg` (OpRegionAlloc).
//   - Loop 2 retains `kept = k` across iterations -> stays on heap `buffer` (OpAllocLinear, zero premature overwrite).
func buffer(n int) []byte {
	return make([]byte, n)
}

func sumEnds(b []byte) int {
	return int(b[0]) + int(b[len(b)-1])
}

func main() {
	total := 0
	for i := 0; i < 200; i++ {
		b := buffer(80000)
		if b[0] != 0 || b[79999] != 0 {
			panic("stale region byte")
		}
		b[0] = byte(i)
		b[79999] = byte(i + 1)
		total += sumEnds(b)
	}
	var kept []byte
	for i := 0; i < 20; i++ {
		k := buffer(2000)
		k[0] = byte(i + 5)
		if i == 0 {
			kept = k
		}
		if kept[0] != 5 {
			panic("retained buffer overwritten")
		}
	}
	fmt.Println(total, int(kept[0]))
}
