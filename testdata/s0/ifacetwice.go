package main

type errT struct{ code int }

func (e errT) Error() string { return "errT" }

type S interface{ Error() string }

func main() {
	var x any = errT{7}
	var y error = errT{8}
	_, ok := x.(S)
	println(ok, y.Error())
}
