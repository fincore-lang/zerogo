package main

type acc struct{ n int }

func (a *acc) add(k int) { a.n += k; println("add", k, a.n) }
func (a acc) show(tag string) { println("show", tag, a.n) }

func order() {
	for i := 0; i < 3; i++ {
		defer println("loop", i)
	}
	x := 1
	defer println("arg", x) // the value now
	x = 2
	defer func() { println("closure", x) }() // the variable
	x = 3
}

func named() (r int) {
	defer func() { r *= 10 }()
	return 4
}

func helper() any { return recover() }

func safe(k int) (out string, err int) {
	defer func() {
		if v := recover(); v != nil {
			out = "recovered"
			err = k
		}
	}()
	if k > 0 {
		panic(k)
	}
	return "fine", 0
}

func notDirect() (got bool) {
	defer func() {
		got = helper() != nil // recover in a function the deferred one calls: nil
		recover()
	}()
	panic("x")
}

func methods() {
	a := &acc{1}
	defer a.add(5)
	v := acc{7}
	defer v.show("first")
	v.n = 100
	a.n = 50
}

func deep(n int) int {
	defer func() { println("unwind", n) }()
	if n == 0 {
		panic("bottom")
	}
	return deep(n-1) + 1
}

func catch() (r int) {
	defer func() { println("caught", recover().(string)); r = -1 }()
	return deep(2)
}

func main() {
	order()
	println(named())
	println(safe(0))
	println(safe(7))
	println(notDirect())
	println(recover() == nil)
	methods()
	println(catch())
	fs := []func(){}
	for i := 0; i < 3; i++ {
		fs = append(fs, func() { println("later", i) })
	}
	for _, f := range fs {
		defer f()
	}
}
