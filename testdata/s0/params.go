package main

type row [9]int
type cell struct {
	f float32
	b bool
	n [2]uint8
}

// More than 64 numbers in the parameters: every structure goes through memory.
func many(a, b, c, d, e, f, g row, k int, x, y cell) (row, cell, int) {
	a[k] += b[8-k] + c[0] + d[k]*e[k] + f[8] - g[k]
	x.n[1] = y.n[0] + uint8(k)
	x.f += y.f
	return a, x, len(a) + k
}

func main() {
	var r [7]row
	for i := range r {
		for j := range r[i] {
			r[i][j] = i*10 + j
		}
	}
	a, x, n := many(r[0], r[1], r[2], r[3], r[4], r[5], r[6], 3, cell{f: 1.5}, cell{0.25, true, [2]uint8{250, 1}})
	println(a[3], a[2], x.f, x.b, x.n[0], x.n[1], n, r[0][3])
}
