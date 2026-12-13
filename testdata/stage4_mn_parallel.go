// Stage 4 M:N Parallel Scheduler Stress & Verification Suite.
// Verifies on 1, 2, and 4 OS worker threads:
//   1. True simultaneous parallel execution across distinct Linux gettid() threads
//   2. >128 concurrent goroutines (200 tasks) with slot reuse & zero dropped tasks
//   3. Thread-safe unbuffered/buffered channels, select, blocked reader + wakeup
//   4. Per-fiber panic/recover isolation across concurrent goroutines
//   5. Early return, large closure (>128B captures), and per-fiber region migration safety
//   6. Timer/I-O pipe wakeup & double-wakeup safety
package main

import (
	"fmt"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

func gettid() uint64 {
	tid, _, _ := syscall.RawSyscall(186, 0, 0, 0) // Linux amd64 SYS_gettid
	return uint64(tid)
}

func testParallelBarrier(procs int) (int, bool) {
	runtime.GOMAXPROCS(procs)
	if procs < 2 {
		var wg sync.WaitGroup
		var sum int64
		for i := 0; i < 4; i++ {
			wg.Add(1)
			v := int64(i + 1)
			go func() {
				defer wg.Done()
				runtime.Gosched()
				atomic.AddInt64(&sum, v)
			}()
		}
		wg.Wait()
		return 1, sum == 10
	}

	var arrived uint64
	var tids [4]uint64
	var wg sync.WaitGroup
	for i := 0; i < procs; i++ {
		wg.Add(1)
		idx := i
		go func() {
			defer wg.Done()
			atomic.StoreUint64(&tids[idx], gettid())
			atomic.AddUint64(&arrived, 1)
			// True OS-thread parallelism proof: all `procs` goroutines must arrive
			// simultaneously WITHOUT yielding!
			for atomic.LoadUint64(&arrived) < uint64(procs) {
			}
		}()
	}
	wg.Wait()
	distinct := 0
	for i := 0; i < procs; i++ {
		if tids[i] == 0 {
			continue
		}
		dup := false
		for j := 0; j < i; j++ {
			if tids[j] == tids[i] {
				dup = true
				break
			}
		}
		if !dup {
			distinct++
		}
	}
	return distinct, distinct == procs
}

func runMigrationTask(id int) int {
	if id == 0 {
		return 0
	}
	acc := 0
	for step := 0; step < 6; step++ {
		buf := make([]byte, 128)
		tag := byte((id + step) & 0xFF)
		for k := 0; k < len(buf); k++ {
			buf[k] = tag
		}
		runtime.Gosched()
		// Verify zero corruption after migration across OS threads!
		for k := 0; k < len(buf); k++ {
			if buf[k] != tag {
				return -1
			}
		}
		acc += int(buf[step])
	}
	if acc >= 0 {
		return id
	}
	return -1
}

func testManyTasksAndMigration(procs int) bool {
	runtime.GOMAXPROCS(procs)
	const nTasks = 200 // > 128!
	ch := make(chan int, 32)
	var wg sync.WaitGroup
	for i := 0; i < nTasks; i++ {
		wg.Add(1)
		id := i
		go func() {
			defer wg.Done()
			ch <- runMigrationTask(id)
		}()
	}
	go func() {
		wg.Wait()
		close(ch)
	}()
	total := 0
	count := 0
	for v := range ch {
		if v < 0 {
			return false
		}
		total += v
		count++
	}
	wantTotal := nTasks * (nTasks - 1) / 2
	return count == nTasks && total == wantTotal
}

func runPanicWorker(id int) (caught string) {
	defer func() {
		if r := recover(); r != nil {
			if s, ok := r.(string); ok {
				caught = s
			}
		}
	}()
	runtime.Gosched()
	if id%2 == 0 {
		panic("boom-even")
	}
	panic("boom-odd")
}

func testPanicRecoverInFibers(procs int) bool {
	runtime.GOMAXPROCS(procs)
	const n = 16
	var okCount int64
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		id := i
		go func() {
			defer wg.Done()
			caught := runPanicWorker(id)
			if (id%2 == 0 && caught == "boom-even") || (id%2 == 1 && caught == "boom-odd") {
				atomic.AddInt64(&okCount, 1)
			}
		}()
	}
	wg.Wait()
	return okCount == n
}

func testLargeClosureAndSelect(procs int) bool {
	runtime.GOMAXPROCS(procs)
	// Capture > 128 bytes (24 int64s = 192 bytes!) in a goroutine closure
	var a0, a1, a2, a3, a4, a5, a6, a7 int64 = 1, 2, 3, 4, 5, 6, 7, 8
	var b0, b1, b2, b3, b4, b5, b6, b7 int64 = 9, 10, 11, 12, 13, 14, 15, 16
	var c0, c1, c2, c3, c4, c5, c6, c7 int64 = 17, 18, 19, 20, 21, 22, 23, 24
	out := make(chan int64)
	go func() {
		runtime.Gosched()
		s := a0 + a1 + a2 + a3 + a4 + a5 + a6 + a7 +
			b0 + b1 + b2 + b3 + b4 + b5 + b6 + b7 +
			c0 + c1 + c2 + c3 + c4 + c5 + c6 + c7
		out <- s
	}()
	// Blocked reader + select wakeup
	dummy := make(chan int64)
	var got int64
	select {
	case v := <-out:
		got = v
	case v := <-dummy:
		got = v
	}
	return got == 300
}

func testPipeIOAndTimerRace(procs int) bool {
	runtime.GOMAXPROCS(procs)
	r, w, err := os.Pipe()
	if err != nil {
		return false
	}
	defer r.Close()
	defer w.Close()

	done := make(chan string, 1)
	go func() {
		var buf [16]byte
		n, rerr := r.Read(buf[:])
		if rerr != nil {
			done <- "err"
			return
		}
		done <- string(buf[:n])
	}()

	go func() {
		time.Sleep(5 * time.Millisecond)
		_, _ = w.Write([]byte("ping"))
	}()

	got := <-done
	if got != "ping" {
		return false
	}

	// Double-wakeup / close-while-reading safety: close pipe while reader is blocked!
	r2, w2, err2 := os.Pipe()
	if err2 != nil {
		return false
	}
	defer r2.Close()
	defer w2.Close()
	closedDone := make(chan bool, 1)
	go func() {
		var buf [8]byte
		_, rerr := r2.Read(buf[:])
		closedDone <- (rerr != nil)
	}()
	time.Sleep(2 * time.Millisecond)
	_ = w2.Close()
	return <-closedDone
}

func testSlotReuseOverCapacity(procs int) bool {
	runtime.GOMAXPROCS(procs)
	// Exceed maxFibers (512) with 600 goroutines to prove zero dropped tasks & clean slot reuse!
	const n = 600
	var sum int64
	var wg sync.WaitGroup
	for i := 1; i <= n; i++ {
		wg.Add(1)
		v := int64(i)
		go func() {
			defer wg.Done()
			runtime.Gosched()
			atomic.AddInt64(&sum, v)
		}()
	}
	wg.Wait()
	return sum == int64(n*(n+1)/2)
}

func main() {
	for _, p := range []int{1, 2, 4} {
		tids, parOK := testParallelBarrier(p)
		manyOK := testManyTasksAndMigration(p)
		panicOK := testPanicRecoverInFibers(p)
		closOK := testLargeClosureAndSelect(p)
		ioOK := testPipeIOAndTimerRace(p)
		reuseOK := testSlotReuseOverCapacity(p)
		fmt.Println("procs", p, "tids_ok:", tids == p && parOK, "many200:", manyOK, "panic:", panicOK, "large_clos:", closOK, "io_timer:", ioOK, "reuse600:", reuseOK)
	}
}
