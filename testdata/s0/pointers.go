package main

type node struct {
	val  int
	next *node
}

type point struct{ x, y int32 }

type shape struct {
	*point
	name string
	box  struct{ lo, hi point }
}

var global = point{3, 4}
var table [5]point

func (p *point) move(dx int32) { p.x += dx; p.y -= dx }
func (p point) sum() int32      { return p.x + p.y }
func (n *node) size() int {
	if n == nil {
		return 0
	}
	return 1 + n.next.size()
}

func push(head **node, v int) { *head = &node{v, *head} }

func swap(a, b *int) { *a, *b = *b, *a }

func escape() (*int, *int) {
	x, y := 1, 2
	return &x, &y
}

func named() (r int, p *int) {
	p = &r
	r = 5
	*p += 2
	return
}

func main() {
	var head *node
	for i := 0; i < 5; i++ {
		push(&head, i*i)
	}
	println(head.size(), head.val, head.next.next.val)
	a, b := 10, 20
	swap(&a, &b)
	println(a, b)
	p := &global
	p.move(5)
	println(global.x, global.y, p.sum(), global.sum())
	q := &table[3]
	q.x = 7
	(*q).y = 8
	println(table[3].x, table[3].y, table[2].x)
	s := shape{point: &point{1, 2}, name: "box"}
	s.x = 40
	s.move(2)
	s.box.hi.move(9)
	println(s.x, s.y, s.point.x, s.box.hi.x, s.box.hi.y, s.sum(), s.name)
	u, v := escape()
	*u += *v
	println(*u, *v, u == v, u != nil)
	r, rp := named()
	println(r, *rp)
	// Each iteration has its own variable.
	var ps [3]*int
	for i := 0; i < 3; i++ {
		ps[i] = &i
		i := i * 10
		_ = &i
	}
	println(*ps[0], *ps[1], *ps[2])
	for i, t := range table {
		if i == 3 {
			t.x = 99
			println(t.x, table[3].x)
		}
	}
	arr := new([4]int)
	for i := range arr {
		arr[i] = i + 1
	}
	arr2 := *arr
	arr2[0] = 50
	println(arr[0], arr2[0], len(arr))
	pp := &p
	(*pp).x = 1
	println(global.x, *pp == p)
	local := point{1, 1}
	local.move(1)
	copyOf := local
	copyOf.move(1)
	println(local.x, copyOf.x, local == copyOf)
	var big [9000]int16
	big[8999] = 12
	k := 8999
	big[k]++
	println(big[k], len(big))
	goto end
end:
	z := 3
	zp := &z
	*zp = 4
	println(z)
}
