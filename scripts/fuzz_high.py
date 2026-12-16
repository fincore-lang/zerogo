#!/usr/bin/env python3
"""Random Go programs with integers through High-MIR, compared with `go run`.

The programs are in class S0: integers of every width, bool, if, for, switch, calls. They end
and do not panic. A program that the compiler refuses is a failure too, because the code may
be right and the check too weak. The first failures stay in --keep.
"""

import argparse
import random
import subprocess
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
TYPES = ["int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64"]


class Gen:
    def __init__(self, seed):
        self.r = random.Random(seed)
        self.n = 0
        self.funcs = []

    def name(self, p="v"):
        self.n += 1
        return f"{p}{self.n}"

    def const(self, t):
        bits = {"8": 8, "16": 16, "32": 32}.get(t.lstrip("uint"), 64)
        lo, hi = (0, 2**bits - 1) if t[0] == "u" else (-(2 ** (bits - 1)), 2 ** (bits - 1) - 1)
        k = self.r.choice([0, 1, 2, 3, 7, 8, 10, 100, hi, hi - 1, lo, self.r.randint(lo, hi), self.r.randint(0, 100)])
        if k < 0 and lo <= -1:
            k = self.r.choice([k, -1])
        return f"{t}({k})"

    def leaf(self, t):
        # Through a call, so that Go does not evaluate (and refuse) constant expressions.
        return f"id_{t}({self.const(t)})"

    def right(self, t, env, d):
        # The left side is never constant, so a constant is allowed here.
        return self.const(t) if self.r.random() < 0.35 else self.expr(t, env, d)

    def expr(self, t, env, d):
        r = self.r
        vs = [v for v, vt in env.items() if vt == t]
        if d <= 0 or r.random() < 0.15:
            return r.choice(vs) if vs and r.random() < 0.8 else self.leaf(t)
        c = r.random()
        a = self.expr(t, env, d - 1)
        if c < 0.5:
            return f"({a} {r.choice(['+', '-', '*', '&', '|', '^', '&^'])} {self.right(t, env, d - 1)})"
        if c < 0.62:  # the divisor is never 0
            return f"({a} {r.choice('/%')} ({self.expr(t, env, d - 1)} | 1))"
        if c < 0.75:
            return f"({a} {r.choice(['<<', '>>'])} ({self.expr(r.choice(['uint', 'uint8', 'uint32']), env, d - 2)} % 70))"
        if c < 0.87:
            u = r.choice(TYPES)
            return f"{t}({self.expr(u, env, d - 1)})"
        if c < 0.93:
            return f"({r.choice('-^')}{a})"
        fs = [f for f in self.funcs if f[2] == t]
        if fs:
            f = r.choice(fs)
            return f"{f[0]}({', '.join(self.expr(p, env, d - 2) for p in f[1])})"
        return a

    def cond(self, env, d):
        r = self.r
        c = r.random()
        if d > 0 and c < 0.3:
            return f"({self.cond(env, d - 1)} {r.choice(['&&', '||'])} {self.cond(env, d - 1)})"
        if d > 0 and c < 0.4:
            return f"!{self.cond(env, d - 1)}"
        t = r.choice(TYPES)
        return f"({self.expr(t, env, 2)} {r.choice(['<', '<=', '>', '>=', '==', '!='])} {self.right(t, env, 2)})"

    def block(self, env, d, loop, ret, ind):
        env = dict(env)
        out = []
        pad = "\t" * ind
        for _ in range(self.r.randint(1, 4)):
            c = self.r.random()
            mut = [v for v in env if not v.startswith("i")]
            if c < 0.3 or not mut:
                t = self.r.choice(TYPES)
                v = self.name()
                out += [f"{pad}{v} := {self.expr(t, env, 3)}", f"{pad}_ = {v}"]
                env[v] = t
            elif c < 0.6 or d <= 0:
                v = self.r.choice(mut)
                op = self.r.choice(["=", "+=", "-=", "*=", "^=", "|=", "&="])
                out.append(f"{pad}{v} {op} {self.expr(env[v], env, 3)}")
            elif c < 0.75:
                out += [f"{pad}if {self.cond(env, 2)} {{"] + self.block(env, d - 1, loop, ret, ind + 1)
                if self.r.random() < 0.6:
                    out += [f"{pad}}} else {{"] + self.block(env, d - 1, loop, ret, ind + 1)
                out.append(pad + "}")
            elif c < 0.88:
                i = self.name("i")
                e2 = dict(env)
                e2[i] = "int"
                out += [f"{pad}for {i} := 0; {i} < {self.r.randint(1, 6)}; {i}++ {{"] + self.block(e2, d - 1, True, ret, ind + 1) + [pad + "}"]
            elif c < 0.95:
                t = self.r.choice(TYPES)
                out.append(f"{pad}switch {self.expr(t, env, 2)} & 3 {{")
                for k in range(self.r.randint(1, 3)):
                    out += [f"{pad}case {k}:"] + self.block(env, d - 1, loop, ret, ind + 1)
                out += [f"{pad}default:"] + self.block(env, d - 1, loop, ret, ind + 1) + [pad + "}"]
            elif loop:
                out.append(f"{pad}if {self.cond(env, 1)} {{ {self.r.choice(['break', 'continue'])} }}")
            elif ret:
                out.append(f"{pad}if {self.cond(env, 1)} {{ return {self.expr(ret, env, 2)} }}")
        return out

    def program(self):
        out = ["package main", ""] + [f"func id_{t}(x {t}) {t} {{ return x }}" for t in TYPES] + [""]
        for _ in range(self.r.randint(1, 4)):
            f = self.name("f")
            ps = [self.r.choice(TYPES) for _ in range(self.r.choice([1, 2, 3, 4, 9, 12]))]
            t = self.r.choice(TYPES)
            env = {f"p{k}": p for k, p in enumerate(ps)}
            out.append(f"func {f}({', '.join(f'{n} {p}' for n, p in env.items())}) {t} {{")
            out += self.block(env, 3, False, t, 1) + [f"\treturn {self.expr(t, env, 3)}", "}", ""]
            self.funcs.append((f, ps, t))
        out.append("func main() {")
        for f, ps, _ in self.funcs:
            for _ in range(3):
                out.append(f"\tprintln({f}({', '.join(self.const(p) for p in ps)}))")
        return "\n".join(out + ["}", ""])


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--count", type=int, default=100)
    ap.add_argument("--seed", type=int, default=1)
    ap.add_argument("--keep", default="")
    a = ap.parse_args()
    bad = skipped = 0
    with tempfile.TemporaryDirectory(prefix="zg_fuzz_") as tmp:
        src, out, ref = Path(tmp) / "a.go", Path(tmp) / "a.out", Path(tmp) / "ref"
        for seed in range(a.seed, a.seed + a.count):
            src.write_text(Gen(seed).program())
            if subprocess.run(["go", "build", "-o", str(ref), str(src)], capture_output=True).returncode != 0:
                skipped += 1  # a constant expression that Go refuses
                continue
            want = subprocess.run([str(ref)], capture_output=True, timeout=20)
            for target in ("linux-amd64", "linux-riscv64"):
                why = ""
                try:
                    b = subprocess.run([str(ROOT / "bin/zerogo"), "build", "--high-mir", f"--target={target}", "-o", str(out), str(src)], capture_output=True, text=True, timeout=120)
                    if b.returncode != 0:
                        why = "refused: " + next((l for l in (b.stderr + b.stdout).splitlines() if "failed" in l or "error" in l), b.stderr[:200])
                    elif target == "linux-amd64":
                        got = subprocess.run([str(out)], capture_output=True, timeout=20)
                        if (got.returncode, got.stderr) != (want.returncode, want.stderr):
                            why = "another output"
                except subprocess.TimeoutExpired:
                    why = "timeout"
                if why:
                    bad += 1
                    print(f"seed {seed} {target}: {why[:230]}")
                    if a.keep:
                        Path(a.keep).mkdir(parents=True, exist_ok=True)
                        (Path(a.keep) / f"{seed}.go").write_text(src.read_text())
    print(f"programs={a.count - skipped} skipped={skipped} failures={bad}")
    return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main())
