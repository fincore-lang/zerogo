package main

type errT struct{ code int }

func (e errT) Error() string { return "errT" }

func main() {
	defer func() {
		r := recover()
		e, ok := r.(error)
		println(ok, e.Error())
	}()
	panic(errT{7})
}
