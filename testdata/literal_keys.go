package main

import "fmt"

type k struct{ a, b string }

var m = map[k]int{{"x", "y"}: 1, {a: "z"}: 2}
var n = map[[2]int]string{{1, 2}: "p", {}: "q"}
var o = map[k][]k{{"x", "y"}: {{"1", "2"}, {}}}

func main() {
	fmt.Println(m[k{"x", "y"}], m[k{"z", ""}], n[[2]int{1, 2}], n[[2]int{}], len(o[k{"x", "y"}]), o[k{"x", "y"}][0].b)
}
