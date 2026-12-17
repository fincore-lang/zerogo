// Package zrun has what the language needs from package runtime of Go on the path through
// High-MIR: comparison of strings, letters of a string, and the growth of a slice. The compiler
// calls these functions for ==, <, range, append and for conversions.
package zrun

import (
	"internal/runtime/gc"
	"unicode/utf8"
)

// Equal is a == b.
func Equal(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Less is a < b.
func Less(a, b string) bool {
	n := min(len(a), len(b))
	for i := 0; i < n; i++ {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return len(a) < len(b)
}

// Rune gives the letter at i and the place of the next one.
func Rune(s string, i int) (rune, int) {
	if c := s[i]; c < utf8.RuneSelf {
		return rune(c), i + 1
	}
	r, n := utf8.DecodeRuneInString(s[i:])
	return r, i + n
}

// OfRune is string(r) for a number of any integer type.
func OfRune(r int64) string {
	if r < 0 || r > utf8.MaxRune {
		r = utf8.RuneError
	}
	var b [utf8.UTFMax]byte
	n := utf8.EncodeRune(b[:], rune(r))
	return string(b[:n])
}

// Runes is []rune(s).
func Runes(s string) []rune {
	n := 0
	for i := 0; i < len(s); n++ {
		_, i = Rune(s, i)
	}
	r := make([]rune, n)
	n = 0
	for i := 0; i < len(s); n++ {
		r[n], i = Rune(s, i)
	}
	return r
}

// OfRunes is string(r).
func OfRunes(r []rune) string {
	var b []byte
	for _, c := range r {
		b = utf8.AppendRune(b, c)
	}
	return string(b)
}

const (
	pageSize = 1 << gc.PageShift
	maxAlloc = 1 << 48
)

// Room is the new capacity when append needs `need` elements of `size` bytes and the slice has
// room for `old`. The rule and the sizes are those of growslice, because a program can see
// them with cap. `plain` says that the elements have no pointers.
func Room(old, need int, size uintptr, plain bool) int {
	if need < 0 {
		panic("runtime error: growslice: len out of range")
	}
	if size == 0 {
		return need
	}
	room := next(need, old)
	if uintptr(room) > maxAlloc/size {
		panic("runtime error: growslice: len out of range")
	}
	return int(round(uintptr(room)*size, plain) / size)
}

func next(need, old int) int {
	double := old + old
	if need > double {
		return need
	}
	const threshold = 256
	if old < threshold {
		return double
	}
	for {
		old += (old + 3*threshold) >> 2
		if uint(old) >= uint(need) {
			break
		}
	}
	if old <= 0 {
		return need
	}
	return old
}

// round is roundupsize.
func round(size uintptr, plain bool) uintptr {
	want := size
	if want <= gc.MaxSmallSize-gc.MallocHeaderSize {
		if !plain && want > gc.MinSizeForMallocHeader {
			want += gc.MallocHeaderSize
		}
		if want <= gc.SmallSizeMax-8 {
			return uintptr(gc.SizeClassToSize[gc.SizeToSizeClass8[(want+gc.SmallSizeDiv-1)/gc.SmallSizeDiv]]) - (want - size)
		}
		return uintptr(gc.SizeClassToSize[gc.SizeToSizeClass128[(want-gc.SmallSizeMax+gc.LargeSizeDiv-1)/gc.LargeSizeDiv]]) - (want - size)
	}
	return (want + pageSize - 1) &^ (pageSize - 1)
}

// Hex is the text of an address in print and println.
func Hex(p uintptr) string {
	const digits = "0123456789abcdef"
	var b [18]byte
	i := len(b)
	for {
		i--
		b[i] = digits[p&15]
		p >>= 4
		if p == 0 {
			break
		}
	}
	i -= 2
	b[i] = '0'
	b[i+1] = 'x'
	return string(b[i:])
}
