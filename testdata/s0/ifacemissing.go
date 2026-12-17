package main

type namer interface{ Name() string }
type sizer interface{ Size() int }
type file struct{ n string }

func (f file) Name() string { return f.n }

type pt struct{ x int }

func get(k int) any {
	if k == 1 { return "str" }
	if k == 2 { return file{"f"} }
	if k == 4 { return nil }
	return pt{1}
}

func main() {
	x := get(2)
	switch 2 {
	case 1:
		println(x.(int))
	case 2:
		println(x.(sizer).Size())
	case 3:
		var n namer = file{"a"}
		println(n.(sizer).Size(), x.(pt).x)
	case 4:
		println(x.(namer).Name())
	case 5:
		var n namer = file{"a"}
		println(n.(*file).n)
	}
}
