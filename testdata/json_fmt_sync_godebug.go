package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"sync"
)

type Item struct {
	ID    int
	Name  string
	Tags  []string
	Valid bool
}

func main() {
	// 1. Upstream encoding/json Marshal + Unmarshal
	in := Item{ID: 42, Name: "zerogo", Tags: []string{"fmir", "no-gc", "go127"}, Valid: true}
	raw, err := json.Marshal(in)
	fmt.Println("json:", string(raw), err)
	var out Item
	err = json.Unmarshal(raw, &out)
	fmt.Println("roundtrip:", out.ID, out.Name, out.Tags, out.Valid, err)

	// 2. Upstream fmt: Sprintf, Fprintf, Errorf(%w), Sscanf, %+v
	var buf bytes.Buffer
	fmt.Fprintf(&buf, "fmt=%q hex=%#04x", "ok\t1", 0x2a)
	fmt.Println(buf.String())
	root := errors.New("io-err")
	wrapped := fmt.Errorf("wrap: %w", root)
	fmt.Println("wrap:", wrapped.Error(), errors.Is(wrapped, root))
	fmt.Printf("struct: %+v\n", in)
	var n1 int
	var w1 string
	scanned, serr := fmt.Sscanf("12345 hello", "%d %s", &n1, &w1)
	fmt.Println("scan:", scanned, serr, n1, w1)

	// 3. Upstream sync: Mutex, TryLock, RWMutex, WaitGroup, Cond
	var mu sync.Mutex
	var rw sync.RWMutex
	var wg sync.WaitGroup
	sum := 0
	for i := 1; i <= 6; i++ {
		v := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			mu.Lock()
			sum += v
			mu.Unlock()
		}()
	}
	wg.Wait()
	rw.RLock()
	snap := sum
	rw.RUnlock()

	var cmu sync.Mutex
	cond := sync.NewCond(&cmu)
	done := false
	go func() {
		cmu.Lock()
		done = true
		cond.Broadcast()
		cmu.Unlock()
	}()
	cmu.Lock()
	for !done {
		cond.Wait()
	}
	cmu.Unlock()
	gotLock := mu.TryLock()
	if gotLock {
		mu.Unlock()
	}
	fmt.Println("sync:", snap, done, gotLock)

	// 4. Upstream crypto/internal/fips140 + internal/godebug + crypto/hmac
	mac := hmac.New(sha256.New, []byte("secret-key"))
	mac.Write([]byte("payload"))
	fmt.Println("hmac:", hex.EncodeToString(mac.Sum(nil)[:8]))

	// 5. Go 64-bit shift & unsigned constant folding parity (strconv.ParseInt/ParseUint)
	const maxU64 = 1<<64 - 1
	var bs int = 64
	pi, perr := strconv.ParseInt("-9876543210", 10, 64)
	pu, uerr := strconv.ParseUint("18446744073709551615", 10, 64)
	fmt.Println("shift:", uint64(maxU64/10+1), uint64(1)<<uint(bs), uint64(1)<<uint(bs)-1, pi, perr, pu, uerr)
}
