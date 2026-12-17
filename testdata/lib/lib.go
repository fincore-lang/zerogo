// A package without main: its functions are translated, and of its imports only what they call.
package lib

import "math"

const Most = math.MaxInt8

func Twice(x float64) float64 {
	println("lib: Twice", x)
	return x * 2
}
