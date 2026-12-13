// FinCore Parity #3 (Go): per-request handler with temporary buffer reclaimed at request end.
package main

func handleReq(id int) int {
	buf := make([]byte, 64)
	acc := 0
	for i := 0; i < len(buf); i++ {
		buf[i] = byte((id*5 + i) & 0xFF)
		acc += int(buf[i])
	}
	return acc
}

func main() {
	total := 0
	for r := 1; r <= 20; r++ {
		total += handleReq(r)
	}
	println(total)
}
