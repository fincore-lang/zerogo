// Package zprint gives print and println the text of a float32 or float64 on the path through
// High-MIR. The runtime of Go calls internal/strconv for this. That package needs slices and
// pointers, which the path does not translate yet; then this package goes away.
//
// The text has the fewest digits that read back as the same number, in the format %g. The
// method is the one of internal/strconv: an interval in decimal from products with one power
// of ten of 128 bits. There the power comes from a table. Here it is computed, and
// scripts/check_print.py compares every power with the exact one.
package zprint

// Text is up to 24 letters, eight in each word, the first one in the lowest byte.
type Text struct {
	N       uint
	A, B, C uint64
}

func (t Text) add(b byte) Text {
	x := uint64(b) << (8 * (t.N & 7))
	if t.N < 8 {
		t.A |= x
	} else if t.N < 16 {
		t.B |= x
	} else {
		t.C |= x
	}
	t.N++
	return t
}

// Letter is letter i of t.
func Letter(t Text, i uint) byte {
	w := t.C
	if i < 8 {
		w = t.A
	} else if i < 16 {
		w = t.B
	}
	return byte(w >> (8 * (i & 7)))
}

func mul64(x, y uint64) (hi, lo uint64) {
	x0, x1 := x&0xFFFFFFFF, x>>32
	y0, y1 := y&0xFFFFFFFF, y>>32
	w := x0 * y0
	t := x1*y0 + w>>32
	u := x0*y1 + t&0xFFFFFFFF
	return x1*y1 + t>>32 + u>>32, u<<32 | w&0xFFFFFFFF
}

// wide is a fraction of 192 bits with the first bit set.
type wide struct{ a, b, c uint64 }

// mul gives the upper bits of the product. It drops what is below them.
func (x wide) mul(y wide) wide {
	p := [3]uint64{x.c, x.b, x.a}
	q := [3]uint64{y.c, y.b, y.a}
	var r [6]uint64
	for i := 0; i < 3; i++ {
		carry := uint64(0)
		for j := 0; j < 3; j++ {
			hi, lo := mul64(p[i], q[j])
			lo += carry
			if lo < carry {
				hi++
			}
			s := r[i+j] + lo
			if s < lo {
				hi++
			}
			r[i+j] = s
			carry = hi
		}
		r[i+3] = carry
	}
	if r[5]>>63 == 0 {
		return wide{r[5]<<1 | r[4]>>63, r[4]<<1 | r[3]>>63, r[3]<<1 | r[2]>>63}
	}
	return wide{r[5], r[4], r[3]}
}

// Pow10 is 10**p as hi<<64 - lo, rounded up, with the first bit of hi set.
func Pow10(p int) (hi, lo uint64) {
	base := wide{a: 5 << 61}
	n := p
	if p < 0 {
		base = wide{0xCCCCCCCCCCCCCCCC, 0xCCCCCCCCCCCCCCCC, 0xCCCCCCCCCCCCCCCC}
		n = -p
	}
	x := wide{a: 1 << 63}
	for ; n > 0; n >>= 1 {
		if n&1 != 0 {
			x = x.mul(base)
		}
		base = base.mul(base)
	}
	hi, lo = x.a, x.b
	if x.c != 0 {
		lo++
		if lo == 0 {
			hi++
		}
	}
	if lo != 0 {
		hi++
	}
	return hi, -lo
}

// scale is x * hi<<64-lo >> s with two bits for the rounding: a half, and the rest.
func scale(x, pmHi, pmLo uint64, s uint) uint64 {
	hi, mid := mul64(x, pmHi)
	if hi>>s<<s != hi {
		return hi>>s | 1
	}
	mid2, _ := mul64(x, pmLo)
	if mid < mid2 {
		hi--
	}
	r := hi >> s
	if mid-mid2 > 1 {
		r |= 1
	}
	return r
}

// shortest gives the number m * 2**e as d * 10**p. The first bit of m is set.
func shortest(m uint64, e, mantBits, minExp int) (d uint64, p int) {
	z := 63 - mantBits
	var low uint64
	if m == 1<<63 && e > minExp {
		p = -(((e+z)*631305 - 261663) >> 21)
		low = m - 1<<uint(z-2)
	} else {
		if e < minExp {
			z += minExp - e
		}
		p = -(((e + z) * 78913) >> 18)
		low = m - 1<<uint(z-1)
	}
	high := m + 1<<uint(z-1)
	odd := m >> uint(z) & 1
	hi, lo := Pow10(p)
	s := uint(-(e + (p*108853)>>15 + 3))
	least := (scale(low, hi, lo, s) + odd + 3) >> 2
	most := (scale(high, hi, lo, s) - odd) >> 2
	if d = most / 10; d*10 >= least {
		return d, 1 - p
	}
	d = least
	if d < most {
		u := scale(m, hi, lo, s)
		d = (u + 1 + u>>2&1) >> 2
	}
	return d, -p
}

// Float gives the text of a pattern of binary64, or of binary32 when single is true.
func Float(bits uint64, single bool) Text {
	mantBits, expBits, bias, minExp := 52, uint(11), -1023, -1085
	if single {
		mantBits, expBits, bias, minExp = 23, 8, -127, -189
	}
	var t Text
	neg := bits>>(expBits+uint(mantBits)) != 0
	exp := int(bits>>uint(mantBits)) & (1<<expBits - 1)
	mant := bits & (1<<uint(mantBits) - 1)
	if exp == 1<<expBits-1 {
		if mant != 0 {
			return t.add('N').add('a').add('N')
		}
		if neg {
			t = t.add('-')
		} else {
			t = t.add('+')
		}
		return t.add('I').add('n').add('f')
	}
	if neg {
		t = t.add('-')
	}
	if exp == 0 {
		if mant == 0 {
			return t.add('0')
		}
		exp++
	} else {
		mant |= 1 << uint(mantBits)
	}
	exp += bias
	for k := 0; k < 64 && mant>>63 == 0; k++ {
		mant <<= 1
		exp--
	}
	d, p := shortest(mant, exp-mantBits, mantBits, minExp)
	for k := 0; k < 20 && d%10 == 0; k++ {
		d /= 10
		p++
	}
	return t.decimal(d, p)
}

// decimal adds d * 10**p in the format %g with the precision 6 for large exponents.
func (t Text) decimal(d uint64, p int) Text {
	n := 1 // digits of d
	one := uint64(1)
	for ; n < 20 && d/one >= 10; n++ {
		one *= 10
	}
	point := n + p // digits before the point
	exp := point - 1
	long := exp < -4 || exp >= 6
	if long {
		point = 1
	} else if point <= 0 {
		t = t.add('0').add('.')
		for k := point; k < 0; k++ {
			t = t.add('0')
		}
	}
	for k := 0; k < n; k++ {
		if k == point && k > 0 {
			t = t.add('.')
		}
		t = t.add('0' + byte(d/one%10))
		one /= 10
	}
	if !long {
		for k := n; k < point; k++ {
			t = t.add('0')
		}
		return t
	}
	t = t.add('e')
	if exp < 0 {
		t = t.add('-')
		exp = -exp
	} else {
		t = t.add('+')
	}
	if exp >= 100 {
		t = t.add('0' + byte(exp/100))
	}
	return t.add('0' + byte(exp/10%10)).add('0' + byte(exp%10))
}
