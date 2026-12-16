package main

func gcd(a, b uint64) uint64 {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

func isPrime(n int) bool {
	if n < 2 {
		return false
	}
	for i := 2; i*i <= n; i++ {
		if n%i == 0 {
			return false
		}
	}
	return true
}

func pow(base, exp, mod int64) int64 {
	var r int64 = 1
	base %= mod
	for exp > 0 {
		if exp&1 == 1 {
			r = r * base % mod
		}
		base = base * base % mod
		exp >>= 1
	}
	return r
}

func main() {
	println(gcd(1071, 462), gcd(1<<40, 1<<33))
	c := 0
	for n := 0; n < 1000; n++ {
		if isPrime(n) {
			c++
		}
	}
	println(c, pow(2, 62, 1000000007), -7/2, -7%2, int8(127)+int8(c))
	var x uint8 = 250
	x += 10
	println(x, true, int32(-1)>>1, uint32(1)<<31)
}
