package main

import (
	"fmt"
	"io"
)

type keepWriter struct {
	saved []byte
}

func (k *keepWriter) Write(p []byte) (int, error) {
	if k.saved == nil {
		k.saved = p
	}
	return len(p), nil
}

func main() {
	kw := &keepWriter{}
	_, _ = io.WriteString(kw, "first-kept")
	_, _ = io.WriteString(kw, "second-msg")
	fmt.Println(string(kw.saved))
}
