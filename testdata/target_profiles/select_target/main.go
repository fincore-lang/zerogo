package main

import "runtime"

func selected() int {
	return targetCode()
}

func main() {
	if runtime.GOOS == "" || runtime.GOARCH == "" {
		panic("missing GOOS/GOARCH")
	}
	if selected() == 0 {
		panic("unexpected targetCode")
	}
}
