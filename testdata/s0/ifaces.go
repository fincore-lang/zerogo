package main

type point struct{ x, y int }

func (p point) Sum() int { return p.x + p.y }

type box struct{ n int }

func (b *box) Sum() int { return b.n * 2 }

type summer interface{ Sum() int }

func total(list []summer) int {
	t := 0
	for _, s := range list {
		t += s.Sum()
	}
	return t
}

func main() {
	var a any = 7
	n, ok := a.(int)
	println(n, ok)
	s, ok2 := a.(string)
	println(s, ok2)
	list := []summer{point{1, 2}, &box{5}, point{3, 4}}
	println(total(list))
	var x summer = point{1, 2}
	var y summer = point{1, 2}
	println(x == y, x != nil, a == any(7), a == any(8))
	println(a.(int) + 1)
}
