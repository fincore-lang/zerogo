package main

type base struct{ id int }

func (b base) ID() int   { return b.id }
func (b *base) Bump()    { b.id++ }

type inner struct{ v int }

func (i *inner) Val() int { return i.v * 3 }

type item struct {
	base
	*inner
	name string
}

type ider interface {
	ID() int
	Bump()
	Val() int
}

func main() {
	it := &item{base{42}, &inner{5}, "x"}
	var i ider = it
	i.Bump()
	i.Bump()
	println(i.ID(), i.Val(), it.id)
}
