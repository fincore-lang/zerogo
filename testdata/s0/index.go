package main

func at(a [4]int32, i int) int32 { return a[i] }

func set(a [4]int32, i int8) [4]int32 { a[i] = 7; return a }

func main() {
	a := [4]int32{1, 2, 3, 4}
	println(at(a, 3), set(a, 2)[2], a[2])
	println(at(a, 4))
}
