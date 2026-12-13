package main

import (
	"bytes"
	"fmt"
	"strings"
	"unicode"
)

var first = readLater()
var middle = record(3)
var later = record(7)
var trace int

func record(n int) int {
	trace = trace*10 + n
	return n
}

func readLater() int { return later + 1 }

func jump(b bool) int {
	switch {
	default:
		if b {
			goto hit
		}
		return 0
	hit:
		return 1
	}
}

func main() {
	fmt.Println(first, middle, later, trace, jump(true), jump(false))
	fmt.Println(unicode.IsLetter('Ж'), unicode.IsDigit('١'), unicode.IsSpace('\u2003'))
	fmt.Println(strings.ToUpper("здравей"), strings.ToLower("HELLO"))
	fmt.Println(strings.IndexRune("бвг", 'в'), bytes.IndexRune([]byte("бвг"), 'г'))
	big := int64(4294967361)
	fmt.Println(string(big), string([]rune{-1, 0xd800, 0x110000, '🙂'}))
}
