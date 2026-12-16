// An explicit panic below two calls.
package main

func check(n uint8) uint8 {
	if n > 200 {
		panic("too large")
	}
	return n + 1
}

func walk(n uint8) uint8 {
	for {
		n = check(n)
	}
}

func main() {
	println("start")
	println(walk(190))
}
