package main

import (
	"fmt"
	"os"
)

// Test B from VISION.md: verify os.Args and os.Environ work without arbitrary
// fixed caps (e.g. >256 args and >512 environment variables).
func main() {
	if len(os.Args) > 1 {
		fmt.Println("argc:", len(os.Args), "first:", os.Args[1], "last:", os.Args[len(os.Args)-1])
	} else {
		fmt.Println("argc:", len(os.Args))
	}
	if v, ok := os.LookupEnv("ZGO_ENV_599"); ok {
		fmt.Println("env599:", v, ok, "getenv0:", os.Getenv("ZGO_ENV_0"), "environ>=600:", len(os.Environ()) >= 600)
	} else {
		_ = os.Setenv("ZGO_TEST_B", "present")
		ev, eok := os.LookupEnv("ZGO_TEST_B")
		fmt.Println("env-local:", ev, eok, os.Getenv("ZGO_TEST_B"))
	}
}
