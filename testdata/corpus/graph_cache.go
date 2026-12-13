// Corpus #5: Bounded object-graph cache with steady-state eviction & warmup check.
package main

import (
	"fmt"
)

type CacheNode struct {
	Key   int
	Value [8]int64
	Next  *CacheNode
}

func main() {
	const capSlots = 64
	const rounds = 2000
	table := make([]*CacheNode, capSlots)
	checksum := int64(0)
	for i := 0; i < rounds; i++ {
		slot := i % capSlots
		n := &CacheNode{Key: i}
		n.Value[0] = int64(i * 3)
		n.Value[7] = int64(i*7 + 1)
		if i >= capSlots && table[slot] != nil {
			checksum += table[slot].Value[0] + table[slot].Value[7]
		}
		table[slot] = n
	}
	liveSum := int64(0)
	for _, n := range table {
		if n != nil {
			liveSum += n.Value[0] + n.Value[7]
		}
	}
	fmt.Println("evicted_sum:", checksum, "live_sum:", liveSum)
}
