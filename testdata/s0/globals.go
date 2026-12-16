package main

type pair struct {
	a int16
	b [3]uint8
}

var (
	total   = first + 10 // first is later in the source and earlier in the order
	first   = next(1)
	second  = next(2)
	x, y    = both(second)
	_       = next(3)
	table   = [4]pair{{1, [3]uint8{1, 2, 3}}, 2: {b: [3]uint8{9}}}
	ratio   float32
	flag    bool = total > 10
	counter int
	big     [1000]int32
	inner   struct {
		pair
		f float64
	}
)

var counter2, _ = y, 3

func next(s int) int { counter += 1; println("next", s, counter); return counter }

func both(n int) (int, float64) { return n * 2, float64(n) / 4 }

func init() {
	println("init 1", total, first, second, x, y, flag, counter2)
	counter *= 10
}

func init() {
	println("init 2", counter)
	for i := range big {
		big[i] = int32(i * i)
	}
}

func swap(i, j int) { table[i], table[j] = table[j], table[i] }

func sum() (s int) {
	for i, v := range big {
		big[i] = 0 // the loop has a copy
		s += int(v)
	}
	return
}

// A local variable with the name of a package variable.
func shadow(total int) int {
	total++
	{
		first := total * 2
		total += first
	}
	return total + first
}

func (p pair) sum() int { return int(p.a) + int(p.b[0]) + int(p.b[1]) + int(p.b[2]) }

func main() {
	old := table
	swap(0, 2)
	table[1].b[counter%3]--
	table[3].a -= 7
	table[3].b[2]++
	println(table[0].sum(), table[1].sum(), table[2].sum(), table[3].sum(), old == table, old[0] == table[2])
	ratio += 1.5
	ratio /= 4
	inner.f = float64(ratio)
	inner.a = 5
	inner.pair.b[1] = 6
	println(ratio, inner.f, inner.a, inner.b[1], inner.pair.sum())
	// Go does not say whether a variable is read before or after a call in one expression.
	before := big[999]
	all := sum()
	println(before, all, big[999], len(big))
	println(shadow(4), total, first)
	for counter = 0; counter < 3; counter++ {
		if counter == 1 {
			goto out
		}
	}
out:
	println(counter)
	i := counter - 2
	println(table[i].a)
}
