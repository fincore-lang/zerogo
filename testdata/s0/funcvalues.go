package main

type counter struct{ n int }

func (c *counter) Add(k int) int { c.n += k; return c.n }
func (c counter) Get() int       { return c.n }

func twice(x int) int { return 2 * x }
func apply(f func(int) int, x int) int { return f(x) }

func adder(base int) func(int) int {
	return func(x int) int { return base + x }
}

func main() {
	println(apply(twice, 5), apply(adder(10), 5))
	sum := 0
	inc := func(k int) { sum += k }
	inc(3)
	inc(4)
	println(sum)
	var fs []func() int
	for i := 0; i < 3; i++ {
		fs = append(fs, func() int { return i * 10 })
	}
	for _, s := range []string{"a", "bb"} {
		fs = append(fs, func() int { return len(s) })
	}
	for _, f := range fs {
		print(f(), " ")
	}
	println()
	c := &counter{1}
	add := c.Add
	get := c.Get
	add(5)
	g := get()
	n := c.n
	a := (*counter).Add(c, 2)
	println(g, n, a, counter.Get(*c))
	var nf func()
	println(nf == nil, add != nil)
	func() { println("now") }()
}
