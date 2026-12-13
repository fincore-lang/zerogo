// FinCore Parity #4 (Go): transferred linear resource with inferred release contract.
package main

type Handle struct {
	fd  int
	val int
}

func openHandle(v int) *Handle {
	return &Handle{fd: 1, val: v}
}

func (h *Handle) Close() {
	h.fd = -1
}

func consume(h *Handle) int {
	v := h.val * 2
	h.Close()
	return v
}

func main() {
	sum := 0
	for i := 1; i <= 10; i++ {
		h := openHandle(i)
		sum += consume(h)
	}
	println(sum)
}
