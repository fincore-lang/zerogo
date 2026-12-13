package main

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"sync"
	"sync/atomic"
)

type node struct {
	n          int
	next, prev atomic.Pointer[node]
}

type readOnly struct{ r *strings.Reader }

func (r readOnly) Read(p []byte) (int, error) { return r.r.Read(p) }

func main() {
	var n uint32 = 4294967295
	fmt.Println(atomic.AddUint32(&n, 1))
	var a int32 = 2147483647
	fmt.Println(atomic.AddInt32(&a, 1))
	fmt.Println(atomic.CompareAndSwapInt32(&a, -2147483648, 7), atomic.CompareAndSwapInt32(&a, 0, 9))
	var bits uint64 = 15
	fmt.Println(atomic.AndUint64(&bits, 6), atomic.OrUint64(&bits, 8), atomic.LoadUint64(&bits))
	var count atomic.Uint64
	count.Store(10)
	fmt.Println(count.Add(2), count.Swap(8), count.CompareAndSwap(8, 9), count.Load())
	x, y := &node{n: 10}, &node{n: 12}
	y.prev.Store(x)
	x.next.Store(y)
	fmt.Println(y.prev.Load().n, x.next.Load().n, x.prev.Load() == nil)
	var v atomic.Value
	v.Store(7)
	fmt.Println(v.Swap(8).(int), v.CompareAndSwap(8, 9), v.Load().(int))

	p := sync.Pool{New: func() any { return -1 }}
	fmt.Println(p.Get().(int))
	for i := 1; i <= 20; i++ {
		p.Put(i)
	}
	for i := 1; i <= 20; i++ {
		value := p.Get().(int)
		if value != -1 && (value < 1 || value > 20) {
			panic("invalid pooled value")
		}
	}
	fmt.Println(p.Get().(int))
	for i := 0; i < 3; i++ {
		written, err := io.Copy(io.Discard, readOnly{strings.NewReader("abc")})
		fmt.Println(written, err == nil)
	}
	var b bytes.Buffer
	written, err := io.Copy(&b, io.MultiReader(strings.NewReader("abc"), bytes.NewReader([]byte("def"))))
	fmt.Println(written, err == nil, b.String())
}
