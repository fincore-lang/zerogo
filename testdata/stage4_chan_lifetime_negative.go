// Stage 4.3 Negative Soundness Counterexample:
// 1. Buffered channel pointer send outlives producer frame (must stay heap, never stack/region!)
// 2. Sender retains alias after sending pointer over channel (cannot linearly drop at send!)
// 3. Context cancellation channel close does NOT prove goroutine completion.
package main

import (
	"fmt"
	"sync"
)

type Msg struct {
	ID int
}

func enqueueMsg(ch chan *Msg, id int) *Msg {
	m := &Msg{ID: id}
	ch <- m // buffered channel outlives enqueueMsg AND caller retains alias `m`!
	return m
}

func clobberStack(depth int) int {
	var pad [64]int
	for i := range pad {
		pad[i] = 9999 + depth
	}
	if depth > 0 {
		return pad[0] + clobberStack(depth-1)
	}
	return pad[0]
}

func main() {
	ch := make(chan *Msg, 3)
	var kept [3]*Msg
	for i := 0; i < 3; i++ {
		kept[i] = enqueueMsg(ch, (i+1)*100)
	}
	_ = clobberStack(4)
	r0 := <-ch
	r1 := <-ch
	r2 := <-ch
	// Verify zero use-after-return corruption AND alias identity preserved!
	same := r0 == kept[0] && r1 == kept[1] && r2 == kept[2]

	// Cancel channel close does not join worker; WaitGroup joins worker cleanly.
	cancelCh := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	res := make(chan int, 1)
	go func() {
		defer wg.Done()
		<-cancelCh
		res <- 77
	}()
	close(cancelCh)
	wg.Wait()
	fmt.Println(r0.ID, r1.ID, r2.ID, same, <-res)
}
