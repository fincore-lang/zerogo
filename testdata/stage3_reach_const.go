package main

import (
	"fmt"
	"runtime"
)

type Heavy struct {
	Data [64]int
}

var sink *Heavy

func deadWindowsOnly() {
	sink = &Heavy{}
	sink.Data[0] = 99
}

type SmallReader struct{ v int }

func (s *SmallReader) Read(p []byte) (int, error) { return 0, nil }

type Special interface {
	SpecialMethod()
}

func main() {
	if runtime.GOOS == "windows" {
		deadWindowsOnly()
	}
	const debug = false
	if debug {
		sink = &Heavy{}
	}
	var x any = &SmallReader{v: 7}
	if _, ok := x.(Special); ok {
		sink = &Heavy{}
	}
	fmt.Println(runtime.GOOS, sink == nil)
}
