package main

import "encoding/json"

// std uses encoding/json under the same name that a.go uses for the local package.
func std() string {
	b, _ := json.Marshal(map[string]int{"a": 1})
	return string(b)
}
