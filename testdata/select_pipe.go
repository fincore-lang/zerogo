package main

import (
	"errors"
	"fmt"
	"io"
)

func main() {
	var disabled chan int
	ch := make(chan int)
	done := make(chan int)
	go func() {
		select {
		case disabled <- 1:
		case ch <- 42:
		}
		select {
		case <-disabled:
		case n := <-ch:
			done <- n
		}
	}()
	select {
	case <-disabled:
	case n, ok := <-ch:
		fmt.Println(n, ok)
	}
	select {
	case disabled <- 2:
	case ch <- 73:
	}
	fmt.Println(<-done)

	a := make(chan int)
	b := make(chan int)
	go func() {
		select {
		case a <- 91:
		case <-disabled:
		}
		select {
		case b <- 12:
			done <- 0
		default:
			done <- 1
		}
	}()
	select {
	case v := <-a:
		fmt.Println(v)
	case <-b:
		fmt.Println("unexpected")
	}
	fmt.Println(<-done)

	r, w := io.Pipe()
	go func() {
		w.Write([]byte("abcd"))
		w.Close()
	}()
	buf := make([]byte, 2)
	for i := 0; i < 3; i++ {
		n, err := r.Read(buf)
		fmt.Println(n, string(buf[:n]), err == io.EOF)
	}
	r.Close()

	reader, writer := io.Pipe()
	failure := errors.New("stop")
	writer.CloseWithError(failure)
	n, err := reader.Read(buf)
	fmt.Println(n, err == failure)
	reader.Close()
}
