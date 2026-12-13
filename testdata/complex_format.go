package main

import (
	"fmt"
	"math"
	"math/cmplx"
	"strconv"
)

func main() {
	for _, s := range []string{"1", "1i", "(1.5-2.25i)", "1e-5+2.5e6i", "-0-0i", "1.234567890123+3.141592653589793i", "NaN+Infi", "-Inf-3i", "bad", "2+"} {
		for _, b := range []int{64, 128} {
			c, e := strconv.ParseComplex(s, b)
			fmt.Println(s, b, e == nil, strconv.FormatComplex(c, 'g', -1, b))
		}
	}
	x := complex(3.0, 4.0)
	fmt.Println(cmplx.Abs(x), cmplx.Sqrt(x), cmplx.Conj(x), cmplx.IsNaN(x), cmplx.IsInf(x), math.Sqrt(2.0))
	fmt.Println(x, real(x), imag(x), complex64(1.25-2.5i))
	fmt.Printf("%T %.2f %v %g\n", x, x, complex64(x), real(x))
	var zero complex128
	for _, v := range []complex128{x / zero, x / complex(math.Inf(1), 0), x / complex(1e200, 1e200), x / complex(1e-200, -1e-200)} {
		fmt.Println(strconv.FormatComplex(v, 'g', -1, 128))
	}
}
