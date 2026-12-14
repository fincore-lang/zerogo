package main

import (
	"fmt"
	"slices"
)

type Greeter interface {
	Greet(id int) string
}

type prefixGreeter struct {
	prefix string
}

func (g prefixGreeter) Greet(id int) string {
	return fmt.Sprintf("%s-%d", g.prefix, id)
}

func worker(g Greeter, id int, out chan string) {
	out <- g.Greet(id)
}

func main() {
	ch := make(chan string, 4)
	g := prefixGreeter{prefix: "goarg"}
	for i := 0; i < 4; i++ {
		go worker(g, i, ch)
	}
	var got []string
	for i := 0; i < 4; i++ {
		got = append(got, <-ch)
	}
	slices.Sort(got)
	for _, s := range got {
		fmt.Println(s)
	}
}
