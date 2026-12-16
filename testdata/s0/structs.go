package main

type point struct{ x, y int }
type box struct {
	lo, hi point
	tag    uint8
	_      bool
}
type wrapped struct {
	box
	n int32
}
type grid [3][2]int16

func (p point) unused() {}

func add(a, b point) point      { return point{a.x + b.x, a.y + b.y} }
func grow(b box, d int) box     { b.lo.x -= d; b.hi = add(b.hi, point{y: d}); b.tag++; return b }
func area(b box) (w, h, all int) {
	w = b.hi.x - b.lo.x
	h = b.hi.y - b.lo.y
	all = w * h
	return
}
func sum3(w, h, all int) int { return w + h + all }

func fill(g grid, k int16) grid {
	for i := range g {
		for j := range g[i] {
			g[i][j] = int16(i*10+j) * k
		}
	}
	return g
}

func total(g grid) (s int16) {
	for _, row := range g {
		for _, v := range row {
			s += v
		}
	}
	return
}

func main() {
	var zero box
	b := box{lo: point{1, 2}, hi: point{5, 9}, tag: 255}
	c := grow(b, 3)
	println(b.lo.x, b.tag, c.lo.x, c.hi.y, c.tag, zero.hi.y)
	println(b == c, b != c, b == box{point{1, 2}, point{5, 9}, 255, true}, zero == box{})
	w, h, all := area(c)
	println(w, h, all, sum3(area(b)))
	q := wrapped{box: c, n: -4}
	q.hi.x, q.lo.x = q.lo.x, q.hi.x
	q.n *= 3
	println(q.hi.x, q.lo.x, q.box.tag, q.n)
	var g grid
	g = fill(g, 3)
	old := g
	g[2][1]++
	g[1] = [2]int16{7, 8}
	println(total(g), total(old), g[1][0], old[1][0], g == old, len(g))
	a := [...]uint8{4: 9, 1: 5, 6}
	k := 2
	a[k], k = a[k]+1, 4
	println(len(a), a[1], a[2], a[k], a[0])
	var e struct{}
	es := [2]struct{}{e, {}}
	println(es == [2]struct{}{}, len(es))
}
