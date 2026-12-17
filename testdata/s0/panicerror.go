package main



type E struct{ c int }

func (e E) Error() string { return "E!" }

type My int
type S struct{ a int }

func main() {
	switch 6 {
	case 1:
		defer println("d1")
		defer func() { panic("second") }()
		panic("first")
	case 2:
		defer func() { r := recover(); println("rec", r != nil); panic("again") }()
		panic("first")
	case 3:
		panic(E{1})
	case 4:
		panic(My(7))
	case 5:
		panic(S{1})
	case 6:
		panic(&boom{"boom"})
	case 7:
		defer func() { panic(recover()) }()
		panic("same")
	}
}

type boom struct{ s string }

func (b *boom) Error() string { return b.s }
