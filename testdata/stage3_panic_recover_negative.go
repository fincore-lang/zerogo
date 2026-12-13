package main

import "fmt"

type MyErr struct {
	Code int
	Msg  string
}

var last any

func trigger(code int) {
	defer func() {
		if r := recover(); r != nil {
			last = r
		}
	}()
	panic(MyErr{Code: code, Msg: "boom"})
}

func main() {
	var saved [3]any
	for i := 0; i < 3; i++ {
		trigger(i + 10)
		saved[i] = last
	}
	for i := 0; i < 3; i++ {
		e := saved[i].(MyErr)
		fmt.Println(e.Code, e.Msg)
	}
}
