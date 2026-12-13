// Corpus #1: Independent CLI log aggregator & severity counter.
package main

import (
	"bufio"
	"fmt"
	"sort"
	"strings"
)

const sampleLog = `2026-12-01 INFO auth user=alice latency=12ms
2026-12-01 WARN db pool=primary latency=85ms
2026-12-01 ERROR auth user=bob reason=expired
2026-12-01 INFO api path=/v1/items latency=9ms
2026-12-01 ERROR db pool=primary reason=timeout
2026-12-01 INFO auth user=carol latency=11ms
2026-12-01 WARN api path=/v1/search latency=140ms
2026-12-01 ERROR auth user=dave reason=bad_sig
`

func main() {
	counts := make(map[string]int)
	bySvc := make(map[string]int)
	sc := bufio.NewScanner(strings.NewReader(sampleLog))
	lines := 0
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 3 {
			continue
		}
		lines++
		counts[fields[1]]++
		bySvc[fields[2]]++
	}
	levels := []string{"ERROR", "INFO", "WARN"}
	for _, lv := range levels {
		fmt.Printf("%s=%d ", lv, counts[lv])
	}
	fmt.Println("lines=", lines)
	svcs := make([]string, 0, len(bySvc))
	for k := range bySvc {
		svcs = append(svcs, k)
	}
	sort.Strings(svcs)
	for _, s := range svcs {
		fmt.Printf("svc:%s=%d\n", s, bySvc[s])
	}
}
