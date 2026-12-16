#!/usr/bin/env python3
"""Compare std/internal/zprint, the text of floats in print, with the library of Go.

Every power of ten is compared with the exact one, so no argument about rounding errors is
needed. The texts are compared for edges and for random patterns of both formats.
"""

import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent

TEST = r'''package zprint

import (
	"math"
	"math/big"
	"math/rand"
	"strconv"
	"strings"
	"testing"
)

func TestPowers(t *testing.T) {
	for p := -348; p <= 347; p++ {
		r := new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(max(p, -p))), nil))
		if p < 0 {
			r.Inv(r)
		}
		one := big.NewInt(1)
		low, high := new(big.Rat).SetInt(new(big.Int).Lsh(one, 127)), new(big.Rat).SetInt(new(big.Int).Lsh(one, 128))
		for r.Cmp(low) < 0 {
			r.Mul(r, big.NewRat(2, 1))
		}
		for r.Cmp(high) >= 0 {
			r.Mul(r, big.NewRat(1, 2))
		}
		want, rest := new(big.Int).QuoRem(r.Num(), r.Denom(), new(big.Int))
		if rest.Sign() != 0 {
			want.Add(want, one)
		}
		hi, lo := Pow10(p)
		got := new(big.Int).Lsh(new(big.Int).SetUint64(hi), 64)
		if got.Sub(got, new(big.Int).SetUint64(lo)); got.Cmp(want) != 0 {
			t.Fatal(p, got, want)
		}
	}
}

// want is the text of println: %e from the exponent 6 on, as in %g with precision 6.
func want(f float64, bits int) string {
	if f == 0 || f != f || math.IsInf(f, 0) {
		return strconv.FormatFloat(f, 'g', -1, bits)
	}
	e := strconv.FormatFloat(f, 'e', -1, bits)
	if x, _ := strconv.Atoi(e[strings.Index(e, "e")+1:]); x < -4 || x >= 6 {
		return e
	}
	return strconv.FormatFloat(f, 'f', -1, bits)
}

func check(t *testing.T, b uint64, single bool) {
	w := want(math.Float64frombits(b), 64)
	if single {
		w = want(float64(math.Float32frombits(uint32(b))), 32)
	}
	x := Float(b, single)
	var g []byte
	for i := uint(0); i < x.N; i++ {
		g = append(g, Letter(x, i))
	}
	if string(g) != w {
		t.Fatalf("%#x %v: %s instead of %s", b, single, g, w)
	}
}

func TestTexts(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for i := 0; i < 2000000; i++ {
		b := r.Uint64()
		switch i % 4 {
		case 1:
			b &^= 1<<52 - 1
		case 2:
			b = math.Float64bits(float64(r.Intn(1000000)) / float64(int(1)<<r.Intn(8)))
		case 3:
			b = math.Float64bits(math.Pow(10, float64(r.Intn(40)-20)) * float64(r.Intn(1000)))
		}
		check(t, b, false)
		check(t, r.Uint64()>>32, true)
	}
	for e := uint64(0); e < 2048; e++ {
		for _, m := range []uint64{0, 1, 2, 1<<51 - 1, 1 << 51, 1<<52 - 2, 1<<52 - 1} {
			check(t, e<<52|m, false)
			check(t, e<<52|m|1<<63, false)
			check(t, e&255<<23|m>>29, true)
		}
	}
}
'''


def main() -> int:
    with tempfile.TemporaryDirectory(prefix="zg_print_") as tmp:
        shutil.copy(ROOT / "std/internal/zprint/float.go", tmp)
        (Path(tmp) / "float_test.go").write_text(TEST)
        (Path(tmp) / "go.mod").write_text("module zprint\n\ngo 1.27\n")
        return subprocess.run(["go", "test", "-v", "."], cwd=tmp).returncode


if __name__ == "__main__":
    sys.exit(main())
