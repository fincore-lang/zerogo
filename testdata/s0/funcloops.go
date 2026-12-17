package main

func main() {
	// Go 1.22: each iteration has its own variable, also when the body changes it.
	var fs []func() int
	for i := 0; i < 6; i++ {
		if i == 2 {
			i++
		}
		fs = append(fs, func() int { return i })
	}
	for i := 0; i < 3; i++ {
		fs = append(fs, func() int { i += 10; return i })
	}
	for k, s := range []string{"x", "yy", "zzz"} {
		fs = append(fs, func() int { return k*100 + len(s) })
	}
	var gs []func() int
	for i, j := 0, 10; i < 3; i, j = i+1, j-1 {
		gs = append(gs, func() int { return i*j })
	}
	for _, f := range fs {
		print(f(), " ")
	}
	for _, g := range gs {
		print(g(), " ")
	}
	println()
	// Two calls of one closure see the same variable.
	c := fs[6]
	println(c(), c())
	// A closure made in a loop and called in it.
	total := 0
	for i := 1; i <= 4; i++ {
		add := func() { total += i }
		add()
	}
	println(total)
}
