// Second program of S0, written before the first run of the new path.
package main

func gcd(a, b uint32) uint32 {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

func collatz(n int64) (steps int) {
	for n != 1 {
		if n%2 == 0 {
			n /= 2
		} else {
			n = 3*n + 1
		}
		steps++
	}
	return
}

func bits(x uint64) int {
	n := 0
	for ; x != 0; x &= x - 1 {
		n++
	}
	return n
}

func isPrime(n int) bool {
	if n < 2 {
		return false
	}
	for d := 2; d*d <= n; d++ {
		if n%d == 0 {
			return false
		}
	}
	return true
}

func class(n int8) uint16 {
	switch {
	case n < 0:
		return 1
	case n == 0, n == 100:
		return 2
	default:
		return uint16(n) << 8
	}
}

func main() {
	println(gcd(1071, 462), collatz(27), bits(0xF0F0_0000_0000_0001))
	count := 0
	for i := range 100 {
		if !isPrime(i) {
			continue
		}
		count++
	}
	println("primes", count, count == 25)
	var small int8 = 127
	small++
	println(small, class(small), class(100), class(3))
	var h uint32 = 2166136261
	for i := uint32(0); i < 10; i++ {
		h = (h ^ i) * 16777619
	}
	println(h, int32(h), h>>7|h<<25, ^h, -7/2, -7%3)
outer:
	for i := 1; ; i++ {
		for j := 1; j < i; j++ {
			if i*j > 50 {
				println(i, j)
				break outer
			}
			if j == 3 {
				continue outer
			}
		}
	}
}
