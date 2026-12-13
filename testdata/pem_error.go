package main

import (
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
)

var writeError = errors.New("write failed")

type failingWriter struct {
	calls int
	allow int
}

func (out *failingWriter) Write(data []byte) (int, error) {
	out.calls++
	if out.calls > out.allow {
		return 0, writeError
	}
	return len(data), nil
}

func main() {
	payload := make([]byte, 129)
	var sink failingWriter
	encoder := base64.NewEncoder(base64.StdEncoding, &sink)
	_, err := encoder.Write(payload)
	before := sink.calls
	closeErr := encoder.Close()
	fmt.Println(err == writeError, closeErr == err, before, sink.calls)

	dest := &failingWriter{allow: 2}
	err = pem.Encode(dest, &pem.Block{Type: "TEST", Bytes: payload})
	fmt.Println(err == writeError, dest.calls)
}
