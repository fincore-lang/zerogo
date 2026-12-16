package main

func divmod(a, b int) (int, int) { return a / b, a % b }

func primes(n int) (count, last int) {
outer:
	for i := 2; i < n; i++ {
		for j := 2; j*j <= i; j++ {
			if i%j == 0 {
				continue outer
			}
		}
		count++
		last = i
	}
	return
}

func find(n int) (i, j int) {
search:
	for i = 0; i < n; i++ {
		for j = 0; j < n; j++ {
			switch {
			case i*j == 42:
				break search
			case j > i+3:
				continue search
			case j == 1:
				break
			default:
				if i == 100 {
					return -1, -1
				}
			}
		}
	}
	return i, j
}

func collatz(n uint) (steps int, top uint) {
	for top = n; n != 1; steps++ {
		if n&1 == 0 {
			n /= 2
			continue
		}
		n = 3*n + 1
		if n > top {
			top = n
		}
	}
	return
}

func pick(k int) (s int) {
	x, y := 1, 2
	switch k {
	case 0:
		x = 10
	case 1, 2:
		x, y = y, x
		if k == 2 {
			break
		}
		y += 100
	default:
		s = 1000
	}
	for i := range 4 {
		if i == k {
			continue
		}
		s += i * x
		x++
	}
	return s + x*1000 + y
}

func insertion(a [8]int) [8]int {
	for i := 1; i < len(a); i++ {
		v := a[i]
		j := i - 1
		for ; j >= 0 && a[j] > v; j-- {
			a[j+1] = a[j]
		}
		a[j+1] = v
	}
	return a
}

func main() {
	q, r := divmod(47, 5)
	q, z := divmod(q, r)
	println(q, r, z)
	println(primes(100))
	println(find(20))
	println(collatz(27))
	println(pick(0), pick(1), pick(2), pick(3), pick(7))
	s := insertion([8]int{5, 2, 9, 1, 5, 6, -3, 0})
	for i, v := range s {
		print(i, ":", v, " ")
	}
	println()
	var last int
	for last = range 5 {
		if last == 3 {
			break
		}
	}
	var i8 int8
	for i8 = 120; i8 > 0; i8++ {
	}
	println(last, i8)
}
