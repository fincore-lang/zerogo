package main

import (
	"crypto"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

func main() {
	h := crypto.SHA256
	fmt.Println(h.Available(), h.Size(), h.String(), crypto.Hash(97).String())
	x := h.New()
	x.Write([]byte("abc"))
	fmt.Println(hex.EncodeToString(x.Sum(nil)), sha256.Size)
}
