package main

func set(a [4]int32, i int8) [4]int32 {
	a[i] = 7
	return a
}

func main() {
	a := set([4]int32{}, 1)
	println(a[1])
	println(set(a, -1)[0])
}
