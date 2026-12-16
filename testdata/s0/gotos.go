package main

func collatz(n int) (steps int) {
again:
	if n == 1 {
		return
	}
	steps++
	if n%2 == 0 {
		n /= 2
		goto again
	}
	n = 3*n + 1
	goto again
}

// The variable x is declared in one part and used in the next ones.
func parts(n int) int {
	if n < 0 {
		goto bad
	}
	{
		x := n
		y, z := 1, uint8(250)
	up:
		x++
		z++
		y *= 2
		if x < 10 {
			goto up
		}
		println(x, y, z)
		if z < 3 {
			goto up
		}
		n += x
	}
	if n > 100 {
		goto large
	}
	return n
large:
	println("large")
	n = -n
bad:
	println("bad", n)
	return n
}

// Out of loops and switches, forward and back.
func out(n int) int {
	s := 0
retry:
	for i := range n {
		for j := 0; ; j++ {
			switch {
			case i*j == 6:
				s += 100
				n--
				goto retry
			case j > 3:
				continue retry
			case i == 5:
				goto done
			}
			s++
			if s > 400 {
				goto fail
			}
		}
	}
	if s%2 == 1 {
		s++
		goto done
	}
	s = -s
done:
	return s
fail:
	return -1
}

func fall(x int) (s int) {
	switch x {
	case 1:
		s = s*10 + 1
		fallthrough
	case 2, 3:
		s = s*10 + 2
		if x == 3 {
			break
		}
		fallthrough
	default:
		s = s*10 + 9
	case 4:
		s = s*10 + 4
		fallthrough
	case 5:
		s = s*10 + 5
		switch {
		case x == 4:
			s = s*10 + 6
			fallthrough
		case x == 99:
			s = s*10 + 7
		}
	case 6:
		return 666
	}
	return s
}

func inCase(n int) (r int) {
	for i := 0; i < n; i++ {
		switch i % 3 {
		case 0:
			k := i
		more:
			r += k
			k -= 3
			if k > 0 {
				goto more
			}
			if r > 60 {
				break
			}
			continue
		case 1:
			if i == 7 {
				goto skip
			}
			r--
		skip:
			r++
		default:
			r += 2
		}
		r *= 2
	}
	return
}

func nested(a, b int) int {
	i, n := 0, 0
outer:
	i++
	if i <= a {
		j := 0
	inner:
		j++
		if j > b {
			goto outer
		}
		if i == j {
			goto inner
		}
		n += i * j
		if n > 1000 {
			goto end
		}
		goto inner
	}
end:
	return n
}

func main() {
	println(collatz(27), collatz(1))
	println(parts(3), parts(-4), parts(200))
	println(out(3), out(8), out(0), out(30))
	for i := range 8 {
		println(i, fall(i))
	}
	println(inCase(5), inCase(9), inCase(14))
	println(nested(4, 5), nested(40, 50), nested(0, 3))
L1:
L2:
	for i := 0; i < 2; i++ {
		if i == 1 {
			break L2
		}
		if collatz(3) == 0 {
			goto L1
		}
	}
}
