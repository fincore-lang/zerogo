// A runtime panic: the lines before it stay, then the message and status 2.
package main

func div(a, b int) int { return a / b }

func main() {
	println("before", div(7, 2))
	for d := 3; ; d-- {
		println(d, div(100, d))
	}
}
