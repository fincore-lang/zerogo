package main

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/hex"
	"fmt"
	"math/big"
	"strings"
	"time"
)

func main() {
	// 1. math/big + embedded interface method promotion (byteReader / fmt.ScanState)
	bi := new(big.Int)
	bi.SetString("644", 8)
	pow := new(big.Int).Exp(big.NewInt(2), big.NewInt(128), nil)
	var scanned big.Int
	_, err1 := fmt.Sscan("18446744073709551617", &scanned)
	fmt.Println("big:", bi, pow, &scanned, err1)

	// 2. upstream time (Date, Format, Parse, Duration, context.WithTimeout)
	t := time.Date(2009, time.November, 10, 23, 0, 0, 0, time.UTC)
	p, err2 := time.Parse(time.RFC3339, "2026-12-13T10:30:45Z")
	dur := 2*time.Hour + 3*time.Minute + 4*time.Second + 500*time.Millisecond
	fmt.Println("time:", t.Format(time.RFC3339), p.Year(), p.Month(), p.Day(), p.Weekday(), dur, err2)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Millisecond)
	defer cancel()
	<-ctx.Done()
	fmt.Println("timeout:", ctx.Err())

	// 3. encoding/csv + encoding/hex
	r := csv.NewReader(strings.NewReader("k,v\nfoo,42\n"))
	recs, err3 := r.ReadAll()
	var csvBuf bytes.Buffer
	w := csv.NewWriter(&csvBuf)
	_ = w.WriteAll(recs)
	dec, err4 := hex.DecodeString("48656c6c6f")
	fmt.Println("csv+hex:", len(recs), strings.TrimSpace(csvBuf.String()), string(dec), err3, err4)
}
