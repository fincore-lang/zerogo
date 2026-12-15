// The compiler patches the zfiber stack size and capture stride after analysis.
// The patch must not change other uses of the same constant values (512, 65536).
package main

import (
	"fmt"
	"sync"
)

type table struct {
	min    int
	chunks [512]uint32
}

var t table

func fill() int {
	n := 0
	for i := 0; i < len(t.chunks); i++ {
		t.chunks[i] = uint32(i)
		n++
	}
	return n
}

func main() {
	var wg sync.WaitGroup
	var mu sync.Mutex
	sum := 0
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(k int) {
			defer wg.Done()
			mu.Lock()
			sum += k
			mu.Unlock()
		}(i)
	}
	wg.Wait()
	big := make([]byte, 65536)
	big[len(big)-1] = 7
	fmt.Println("filled", fill(), "last", t.chunks[511], "big", len(big), big[65535], "sum", sum)
}
