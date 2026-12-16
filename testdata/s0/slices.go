package main

type rec struct {
	id   int
	tags []string
}

var all []rec
var grown []int

func grow(n int) (last, changes int) {
	var s []int
	for i := 0; i < n; i++ {
		s = append(s, i)
		grown = s
		if cap(s) != last {
			last = cap(s)
			changes++
		}
	}
	return
}

func reverse(s []int) {
	for i, j := 0, len(s)-1; i < j; i, j = i+1, j-1 {
		s[i], s[j] = s[j], s[i]
	}
}

func show(s []int) {
	print(len(s), " ", cap(s), ":")
	for _, v := range s {
		print(" ", v)
	}
	println()
}

func variety(x any3) {}

type any3 = [3]byte

func main() {
	show(nil)
	s := []int{1, 2, 3, 5: 6}
	show(s)
	reverse(s)
	show(s[1:4])
	show(s[:2:3])
	t := append(s[:2:3], 7)
	t = append(t, 8, 9)
	show(t)
	show(s)
	println(copy(s[1:], s), copy(s, []int{}))
	show(s)
	for n := 1; n < 3000; n = n*3 + 1 {
		a, b := grow(n)
		println(n, a, b)
	}
	m := make([][]byte, 3, 10)
	for i := range m {
		m[i] = make([]byte, i+1)
		for j := range m[i] {
			m[i][j] = byte('a' + i + j)
		}
	}
	println(len(m), cap(m), string(m[2]), string(m[0]))
	m = append(m, []byte("xyz"), nil)
	println(len(m), m[4] == nil, m[3] != nil, len(m[4]))
	all = append(all, rec{1, []string{"a", "b"}}, rec{id: 2})
	all[1].tags = append(all[1].tags, all[0].tags...)
	all[1].tags[0] = "changed"
	println(all[0].tags[0], all[1].tags[0], len(all[1].tags), all[1].id)
	var arr [6]uint16
	w := arr[2:5]
	w[0] = 9
	w = append(w, 10)
	println(arr[2], arr[5], len(w), cap(w))
	ptrs := []*rec{{id: 5}, {7, nil}}
	ptrs[0].id++
	println(ptrs[0].id, ptrs[1].id)
	b := append([]byte("ab"), "cd"...)
	b = append(b, b...)
	println(string(b), len(b))
	clear(b[1:3])
	println(b[0], b[1], b[2], b[3])
	e := make([]struct{}, 4)
	e = append(e, struct{}{})
	println(len(e))
	sum := 0
	for i := range 4 {
		sum += s[i] << i
	}
	println(sum, min("b", "a", "c"), max("b", "a", "c"))
	type pair struct{ a, b []int }
	x := pair{a: []int{1}}
	y := x
	y.a[0] = 4
	y.b = append(y.b, 1)
	println(x.a[0], x.b == nil, len(y.b))
}
