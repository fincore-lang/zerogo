// Written after the last change of the S0 stage: it must pass without a new one.
package main

func hanoi(n int, from, to, via uint8) int {
	if n == 0 {
		return 0
	}
	return hanoi(n-1, from, via, to) + 1 + hanoi(n-1, via, to, from)
}

func crc16(data uint64, n int) uint16 {
	crc := uint16(0xFFFF)
	for i := 0; i < n; i++ {
		crc ^= uint16(data>>(8*uint(i))&0xFF) << 8
		for range 8 {
			if crc&0x8000 != 0 {
				crc = crc<<1 ^ 0x1021
			} else {
				crc <<= 1
			}
		}
	}
	return crc
}

func isqrt(n uint64) uint64 {
	lo, hi := uint64(0), uint64(1)<<32
	for lo+1 < hi {
		mid := lo + (hi-lo)/2
		if mid*mid <= n {
			lo = mid
		} else {
			hi = mid
		}
	}
	return lo
}

func powmod(base, exp, mod uint64) uint64 {
	result := uint64(1)
	base %= mod
	for exp > 0 {
		if exp&1 == 1 {
			result = result * base % mod
		}
		base = base * base % mod
		exp >>= 1
	}
	return result
}

func ackermann(m, n int) int {
	switch {
	case m == 0:
		return n + 1
	case n == 0:
		return ackermann(m-1, 1)
	}
	return ackermann(m-1, ackermann(m, n-1))
}

func main() {
	println("hanoi", hanoi(8, 1, 3, 2))
	println("crc", crc16(0x3837363534333231, 8))
	println("isqrt", isqrt(1<<62), isqrt(99), isqrt(1234567890123456789))
	println("powmod", powmod(3, 1000003, 1000000007), powmod(2, 62, 97))
	println("ackermann", ackermann(2, 5))
	sum := int16(0)
	for i := int16(-300); i <= 300; i += 7 {
		sum += i * i
	}
	println(sum, -sum/13, -sum%13)
}
