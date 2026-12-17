package main

type shape interface {
	Area() int
	Name() string
}

type sq struct{ a int }
type rect struct{ a, b int }
type tri struct{ b, h int }
type dot struct{}
type line struct{ n int }
type big struct{ s [4]int }

func (s sq) Area() int     { return s.a * s.a }
func (s sq) Name() string  { return "sq" }
func (r rect) Area() int   { return r.a * r.b }
func (r rect) Name() string { return "rect" }
func (t tri) Area() int    { return t.b * t.h / 2 }
func (t tri) Name() string { return "tri" }
func (dot) Area() int      { return 0 }
func (dot) Name() string   { return "dot" }
func (l *line) Area() int  { return l.n }
func (l *line) Name() string { return "line" }
func (b big) Area() int    { return b.s[0] + b.s[1] + b.s[2] + b.s[3] }
func (b big) Name() string { return "big" }

func main() {
	all := []shape{sq{3}, rect{2, 5}, tri{4, 3}, dot{}, &line{7}, big{[4]int{1, 2, 3, 4}}}
	sum := 0
	for i, s := range all {
		sum += s.Area() * (i + 1)
		print(s.Name(), " ")
	}
	println(sum)
	v, ok := all[4].(*line)
	println(v.n, ok)
	_, ok = all[0].(rect)
	println(ok)
}
