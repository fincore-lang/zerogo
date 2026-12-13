// FinCore Parity #1 (Go): loop-scoped temporary buffer (inferred physical region).
package main

func allocScratch(n int) []byte { return make([]byte, n) }

func main() {
	sum := 0
	for i := 0; i < 64; i++ {
		buf := allocScratch(128)
		for k := 0; k < len(buf); k++ {
			buf[k] = byte((i + k) & 0xFF)
		}
		sum += int(buf[0]) + int(buf[127])
	}
	println(sum)
}
