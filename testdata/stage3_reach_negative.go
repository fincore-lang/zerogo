package main

import (
	"fmt"
	"os"
)

type Heavy struct {
	Data [64]int
}

var sink *Heavy

func main() {
	if len(os.Args) > 9999 {
		sink = &Heavy{}
	}
	fmt.Println(sink == nil)
}
