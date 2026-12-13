// FinCore Parity #2 (Go): constructor returning caller-owned object (inferred caller region).
package main

type Pair struct {
	A int64
	B int64
}

func makePair(a, b int64) *Pair {
	return &Pair{A: a, B: b}
}

func main() {
	total := int64(0)
	for i := int64(1); i <= 16; i++ {
		p := makePair(i, i*i)
		total += p.A + p.B
	}
	println(total)
}
