package main

type namer interface{ Name() string }
type sizer interface{ Size() int }

type file struct{ n string; s int }

func (f file) Name() string { return f.n }
func (f file) Size() int    { return f.s }

type dir struct{ n string }

func (d *dir) Name() string { return d.n }

type myErr struct{ code int }

func (e *myErr) Error() string { return "code" }

func find(ok bool) error {
	if ok {
		return nil
	}
	return &myErr{7}
}

func kind(x any) int {
	switch v := x.(type) {
	case nil:
		return -1
	case int:
		return v * 2
	case string:
		return len(v)
	case bool, uint8:
		return 100
	case sizer:
		return v.Size() + 1000
	case namer:
		return len(v.Name()) + 2000
	default:
		return 0
	}
}

func main() {
	println(kind(nil), kind(21), kind("abcd"), kind(true), kind(uint8(1)), kind(file{"f", 9}), kind(&dir{"dd"}), kind(1.5))
	var n namer = file{"abc", 3}
	if s, ok := n.(sizer); ok {
		println("size", s.Size())
	}
	var d namer = &dir{"x"}
	_, ok := d.(sizer)
	println(ok)
	err := find(false)
	if err != nil {
		println(err.Error())
	}
	if e, ok := err.(*myErr); ok {
		println(e.code)
	}
	println(find(true) == nil)
	var a any = n
	m := a.(namer)
	println(m.Name())
	s := a.(sizer)
	println(s.Size())
}
