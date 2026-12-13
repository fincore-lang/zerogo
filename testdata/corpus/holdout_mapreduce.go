// Holdout #2: Parallel M:N MapReduce word-frequency counter (GOMAXPROCS=4).
package main

import (
	"fmt"
	"runtime"
	"sort"
	"strings"
	"sync"
)

func main() {
	runtime.GOMAXPROCS(4)
	shards := []string{
		"go zero gc fast safe go",
		"fast native static region go",
		"safe zero fiber parallel fast",
		"region static safe go zero",
	}
	type pair struct {
		word  string
		count int
	}
	results := make(chan map[string]int, len(shards))
	var wg sync.WaitGroup
	for _, s := range shards {
		wg.Add(1)
		text := s
		go func() {
			defer wg.Done()
			local := make(map[string]int)
			for _, w := range strings.Fields(text) {
				local[w]++
			}
			results <- local
		}()
	}
	go func() {
		wg.Wait()
		close(results)
	}()

	merged := make(map[string]int)
	for part := range results {
		for k, v := range part {
			merged[k] += v
		}
	}
	words := make([]string, 0, len(merged))
	for k := range merged {
		words = append(words, k)
	}
	sort.Strings(words)
	for _, w := range words {
		fmt.Printf("%s=%d\n", w, merged[w])
	}
}
