package main

import "example.com/target_profiles/unixonly"

func main() {
	if unixonly.Value() != 1 {
		panic("unexpected unixonly value")
	}
}
