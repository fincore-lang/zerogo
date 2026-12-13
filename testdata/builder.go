package main

import (
	"fmt"
	"strings"
)

func main() {
	var buf strings.Builder
	buf.Grow(19)
	fmt.Println(buf.Len(), buf.Cap() >= 19)
	buf.WriteString("abc")
	first := buf.String()
	buf.WriteByte('d')
	buf.Write([]byte("ef"))
	buf.Grow(100)
	fmt.Println(buf.String(), buf.Cap() >= 106)
	buf.Reset()
	fmt.Println(buf.Len(), buf.Cap())
	buf.WriteRune('я')
	fmt.Println(first, buf.String())
	fmt.Println(strings.NewReplacer("aa", "A").Replace("aaaaaaa"))
	fmt.Println(strings.NewReplacer("ab", "A", "b", "B").Replace("ababa"))
}
