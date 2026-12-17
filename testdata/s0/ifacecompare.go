package main

type pair struct {
	a int
	s string
}

func main() {
	var x, y any = pair{1, "a"}, pair{1, "a"}
	var z any = pair{2, "a"}
	var w any = 1
	var p, q any = 1.5, 1.5
	println(x == y, x == z, x == w, w == any(1), p == q, x != nil)
	var s, t any = []int{1}, []int{1}
	println(s == t)
}
