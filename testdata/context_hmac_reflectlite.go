package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/sha512"
	"errors"
	"fmt"
	"sort"
	"time"
)

type ctxKey string

type myErr struct {
	code int
}

func (e *myErr) Error() string { return "myErr" }

type wrapErr struct {
	inner error
}

func (w *wrapErr) Error() string { return "wrapErr" }
func (w *wrapErr) Unwrap() error { return w.inner }

func main() {
	// 1. Upstream crypto/hmac (SHA-256, SHA-512, long key > blocksize, Reset, Equal)
	mac1 := hmac.New(sha256.New, []byte("secret-key"))
	mac1.Write([]byte("hello world"))
	sum1 := mac1.Sum(nil)
	mac1.Reset()
	mac1.Write([]byte("hello world"))
	sum2 := mac1.Sum(nil)
	fmt.Printf("hmac256: %x %v\n", sum1[:8], hmac.Equal(sum1, sum2))

	longKey := make([]byte, 140)
	for i := range longKey {
		longKey[i] = byte(i)
	}
	mac512 := hmac.New(sha512.New, longKey)
	mac512.Write([]byte("payload"))
	fmt.Printf("hmac512: %x %d\n", mac512.Sum(nil)[:8], mac512.Size())

	// 2. Upstream internal/reflectlite via sort.Slice + errors.Is + errors.As
	nums := []int{5, 1, 4, 2, 3}
	sort.Slice(nums, func(i, j int) bool { return nums[i] < nums[j] })
	fmt.Println("sort.Slice int:", nums[0], nums[1], nums[2], nums[3], nums[4])

	words := []string{"delta", "alpha", "gamma", "beta"}
	sort.Slice(words, func(i, j int) bool { return words[i] < words[j] })
	fmt.Println("sort.Slice str:", words[0], words[1], words[2], words[3])

	base := &myErr{code: 42}
	wrapped := &wrapErr{inner: base}
	var target *myErr
	okAs := errors.As(wrapped, &target)
	fmt.Println("errors:", errors.Is(wrapped, base), okAs, target.code)

	// 3. Upstream context (WithValue, WithCancel, WithCancelCause, Cause, WithTimeout)
	vctx := context.WithValue(context.Background(), ctxKey("lang"), "Go")
	fmt.Println("ctx.Value:", vctx.Value(ctxKey("lang")), vctx.Value(ctxKey("missing")) == nil)

	causeErr := errors.New("boom")
	parent, cancelParent := context.WithCancelCause(vctx)
	child, cancelChild := context.WithCancel(parent)
	defer cancelChild()
	cancelParent(causeErr)
	<-child.Done()
	fmt.Println("ctx.Cancel:", parent.Err() == context.Canceled, child.Err() == context.Canceled, context.Cause(child) == causeErr)

	tctx, tcancel := context.WithTimeout(context.Background(), 5*time.Millisecond)
	defer tcancel()
	<-tctx.Done()
	fmt.Println("ctx.Timeout:", tctx.Err() == context.DeadlineExceeded)
}
