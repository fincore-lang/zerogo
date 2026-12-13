package main

import (
	"encoding/json"
	"fmt"
	"maps"
)

func main() {
	m1 := map[string]int{"one": 1, "two": 2, "three": 3}
	c := maps.Clone(m1)
	c["two"] = 22
	c["four"] = 4
	maps.DeleteFunc(c, func(k string, v int) bool { return v%2 == 0 })
	dst := map[string]int{"a": 10}
	maps.Copy(dst, c)
	raw, err := json.Marshal(m1)
	var m2 map[string]int
	err2 := json.Unmarshal(raw, &m2)
	fmt.Println("maps:", m1, dst, string(raw), m2, err, err2)
}
