package main

import (
	"fmt"

	"file_imports/internal/json"
)

var enc = json.Encoder{}

func local() string {
	return string(enc.AppendInt(nil, 1))
}

func main() {
	fmt.Println(local(), std())
}
