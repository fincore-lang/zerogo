package main

import (
	"fmt"
	"io"
)

type countWriter struct {
	total int
}

func (c *countWriter) Write(p []byte) (int, error) {
	for _, b := range p {
		c.total += int(b)
	}
	return len(p), nil
}

type ByteSink interface {
	Consume(p []byte) int
}

type xorSink struct {
	acc int
}

func (x *xorSink) Consume(p []byte) int {
	for _, b := range p {
		x.acc ^= int(b)
	}
	return len(p)
}

func feedSink(s ByteSink, msg string) int {
	return s.Consume([]byte(msg))
}

func main() {
	cw := &countWriter{}
	xs := &xorSink{}
	n := 0
	for i := 0; i < 200; i++ {
		_, err := io.WriteString(cw, "hello zero-heap!")
		if err != nil {
			panic("write failed")
		}
		n += feedSink(xs, "region-backed")
	}
	fmt.Println(cw.total, xs.acc, n)
}
