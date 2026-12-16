package main

type celsius float64
type point struct {
	x, y float32
	name int8
}

const maxFloat32 = 0x1p127 * (1 + (1 - 0x1p-23))

func convert(x float64) {
	println(x, int64(x), int32(x), int16(x), int8(x), int(x), uint64(x), uint32(x), uint16(x), uint8(x), uint(x), uintptr(x))
	y := float32(x)
	println(y, int64(y), int32(y), int8(y), uint64(y), uint32(y), uint8(y), float64(y) == x)
}

func fromInt(i int64) {
	println(float64(i), float32(i), float64(uint64(i)), float32(uint64(i)), float32(int32(i)), float64(uint32(i)), float32(uint8(i)), float64(int16(i)))
}

func order(a, b float64) {
	println(a < b, a <= b, a > b, a >= b, a == b, a != b, min(a, b), max(a, b), -a, a+b, a-b, a*b, a/b)
}

func newton(x float64) (r float64, n int) {
	r = x
	for old := 0.0; r != old && n < 100; n++ {
		old = r
		r = (r + x/r) / 2
	}
	return
}

func mean(ps [3]point) (m point) {
	for _, p := range ps {
		m.x += p.x
		m.y += p.y
	}
	m.x /= 3
	m.y /= float32(len(ps))
	m.name--
	return
}

func kind(x float64) int {
	switch x {
	case 0:
		return 0
	case 1.5:
		return 1
	}
	return 2
}

func main() {
	zero := 0.0
	inf := 1 / zero
	nan := zero / zero
	for _, x := range [...]float64{0, -zero, 0.5, -0.5, 1.5, -1, 127.9, 300, -129, 65535.5, 2147483647.5, 2147483648, -2147483649, 4294967296, 1 << 62, 1 << 63, 1 << 64, 1e30, -1e30, 1e-46, 1e39, 5e-324, maxFloat32, 16777217, inf, -inf, nan, -nan} {
		convert(x)
	}
	for _, i := range [...]int64{0, 1, -1, 1<<53 + 1, 1<<63 - 1, -1 << 63, 1<<24 + 1, -1<<62 - 1, 0x7FFFFFBFFFFFFFFF, 0x7FFFFFC000000000, -0x3FFFFFFFFFFFFBFF, -2048, -1025} {
		fromInt(i)
	}
	values := [...]float64{0, -zero, 1, -2.5, 5e-324, 1.7976931348623157e308, inf, -inf, nan}
	for _, a := range values {
		for _, b := range values {
			order(a, b)
		}
	}
	println(newton(2))
	println(newton(1e300))
	m := mean([3]point{{1, 2, 3}, {0.1, 0.2, 0}, {1e10, -1e-10, 0}})
	println(m.x, m.y, m.name, m == point{m.x, m.y, -1}, m == point{0, m.y, -1})
	var c celsius = 36.6
	c++
	c *= 2
	println(c, float32(c), kind(0), kind(-zero), kind(1.5), kind(nan), kind(float64(c)))
	println(1e5, 1e6, 123456.5, 1234567.0, 0.0001, 0.00001, 1e100, 1e-100, 100000.0, 99999.9, float32(0.1), float32(1)/3, 1.0/3)
	println(nan == nan, nan != nan, [1]float64{nan} == [1]float64{nan}, 0x1p-1074, 3.0)
	panic(float32(c))
}
