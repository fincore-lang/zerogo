// Jumps through loops and switches, and the edges of integer operations.
package main

const limit = 1 << 40

type Celsius int16

func pick(i int) int {
	total := 0
loop:
	for k := 0; k < 10; k++ {
		switch {
		case k == i:
			total += 100
			break
		case k > 7:
			break loop
		case k == 4:
			continue
		}
		total += k
	}
	return total
}

func nested() (n int) {
a:
	for i := range 5 {
	b:
		for j := range 5 {
			for k := range 5 {
				switch k + j {
				case 3:
					continue b
				case 6:
					continue a
				case i + 20:
					break a
				}
				n += i*j + k
			}
		}
	}
	return n
}

func both(a, b bool) bool { return a && !b || b && !a }

func main() {
	for i := 0; i < 10; i++ {
		print(pick(i), " ")
	}
	println()
	println(nested(), both(true, false), both(true, true))
	var t Celsius = -300
	t -= 32700
	println(t, t>>3, uint16(t)>>3, limit)
	x := uint64(1)
	var n uint = 63
	println(x<<n, x<<(n+1), int64(x<<n), int64(x<<n)>>n)
	println(min(3, n), max(-1, int(t)), -9223372036854775808)
	low := int64(-9223372036854775808)
	minus := int64(-1)
	println(low/minus, low%minus, low*minus)
	println(0x7fffffffffffffff&^0xff, 'a', uint8(300&0xff))
}
