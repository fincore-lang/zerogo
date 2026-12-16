#!/usr/bin/env python3
"""Random Go programs with numbers through High-MIR, compared with `go run`.

The programs have integers of every width, float32, float64, bool, structures, arrays, if, for, switch, labels, goto, fallthrough,
calls with several results, recursion and package variables. Only main changes these, because Go
does not say when an expression with a call reads them. The programs end. Some of them panic: by a division, a shift,
an index or a call of panic. Then the output must be the start of that of Go, with the same
status, because Go also writes the calls. A program that the compiler refuses is a failure too,
because the code may be right and the check too weak. The failures stay in --keep.
"""

import argparse
import random
import subprocess
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
TYPES = ["int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64"]
FLOATS = ["float32", "float64"]


class Gen:
    def __init__(self, seed):
        self.r = random.Random(seed)
        self.n = 0
        self.funcs = []  # name, parameter types, result types, recursive
        self.panics = self.r.random() < 0.4
        self.aggs = {}

    def types(self):
        """Structures and arrays of the program; later ones can contain earlier ones."""
        out = []
        for _ in range(self.r.randint(1, 3)):
            name = self.name("T")
            part = lambda: self.r.choice(TYPES + FLOATS + list(self.aggs) * 3)
            if self.r.random() < 0.5:
                fs = [(f"f{k}", part()) for k in range(self.r.randint(1, 4))]
                self.aggs[name] = ("struct", fs)
                out.append(f"type {name} struct {{ {'; '.join(f'{f} {t}' for f, t in fs)} }}")
            else:
                n, t = self.r.randint(1, 4), part()
                self.aggs[name] = ("array", n, t)
                out.append(f"type {name} [{n}]{t}")
        return out

    def number(self):
        return self.r.choice(FLOATS if self.r.random() < 0.25 else TYPES)

    def any(self):
        return self.r.choice(list(self.aggs)) if self.r.random() < 0.3 else self.number()

    def places(self, env, t):
        """Places of type t in the variables: names, fields and elements."""
        out = []

        def walk(e, et, d):
            if et == t:
                out.append(e)
            a = self.aggs.get(et)
            if a is None or d == 0:
                return
            if a[0] == "struct":
                for f, ft in a[1]:
                    walk(f"{e}.{f}", ft, d - 1)
            else:
                # A short index expression: a variable modulo the length, or a constant.
                ints = [v for v, vt in env.items() if vt in ("uint", "uint8", "uint32")]
                i = f"{self.r.choice(ints)}%{a[1]}" if ints and self.r.random() < 0.6 else str(self.r.randrange(a[1]))
                signed = [v for v, vt in env.items() if vt in ("int", "int8", "int64")]
                if self.panics and signed and self.r.random() < 0.3:
                    i = self.r.choice(signed)
                walk(f"{e}[{i}]", a[2], d - 1)

        for v, vt in env.items():
            walk(v, vt, 3)
        return out

    def build(self, t, env, d):
        """A value of a structure or an array type."""
        a = self.aggs[t]
        ps = self.places(env, t)
        if ps and self.r.random() < 0.6:
            return self.r.choice(ps)
        fs = [f for f in self.funcs if f[2] == [t] and not f[3]]
        if fs and d > 0 and self.r.random() < 0.3:
            return self.call(self.r.choice(fs), env, d)
        if a[0] == "struct":
            return f"{t}{{{', '.join(f'{f}: {self.value(ft, env, d - 1)}' for f, ft in a[1] if self.r.random() < 0.8)}}}"
        return f"{t}{{{', '.join(self.value(a[2], env, d - 1) for _ in range(self.r.randint(0, a[1])))}}}"

    def value(self, t, env, d):
        return self.build(t, env, d) if t in self.aggs else self.expr(t, env, d)

    def call(self, f, env, d):
        args = [self.value(p, env, d - 2) for p in f[1]]
        if f[3]:  # the first parameter counts the calls down
            args[0] = str(self.r.randint(0, 6))
        return f"{f[0]}({', '.join(args)})"

    def name(self, p="v"):
        self.n += 1
        return f"{p}{self.n}"

    def const(self, t):
        if t in FLOATS:
            big, small = ("3.4028234663852886e38", "1e-45") if t == "float32" else ("1.7976931348623157e308", "5e-324")
            k = self.r.choice(["0", "1", "0.5", "-1.5", "0.1", "3", "1e10", "-1e6", "16777217", "9007199254740993", big, "-" + big, small, "1.1754943508222875e-38", "9.3e18", "2147483648", "-2147483649", repr(self.r.uniform(-1000, 1000)), repr(self.r.uniform(-1, 1) * 10 ** self.r.randint(-30, 30))])
            return f"{t}({k})"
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

    def float(self, t, env, d):
        r = self.r
        vs = self.places(env, t)
        c = r.random()
        if d <= 0 or c < 0.15:
            return r.choice(vs) if vs and r.random() < 0.8 else self.leaf(t)
        a = self.expr(t, env, d - 1)
        if c < 0.65:
            b = self.right(t, env, d - 1)
            o = r.choice("+-*/")
            return f"({a} {o} {self.expr(t, env, d - 1) if o == '/' else b})"
        if c < 0.8:
            return f"{t}({self.expr(r.choice(TYPES + FLOATS), env, d - 1)})"
        if c < 0.88:
            return f"(-{a})"
        if c < 0.94:
            return f"{r.choice(['min', 'max'])}({a}, {self.expr(t, env, d - 1)})"
        fs = [f for f in self.funcs if f[2] == [t]]
        return self.call(r.choice(fs), env, d) if fs else a

    def expr(self, t, env, d):
        if t in FLOATS:
            return self.float(t, env, d)
        r = self.r
        vs = self.places(env, t)
        if d <= 0 or r.random() < 0.15:
            return r.choice(vs) if vs and r.random() < 0.8 else self.leaf(t)
        c = r.random()
        a = self.expr(t, env, d - 1)
        if c < 0.5:
            return f"({a} {r.choice(['+', '-', '*', '&', '|', '^', '&^'])} {self.right(t, env, d - 1)})"
        if c < 0.62:  # the divisor is never 0
            if self.panics and r.random() < 0.3:
                return f"({a} {r.choice('/%')} {self.expr(t, env, d - 1)})"
            return f"({a} {r.choice('/%')} ({self.expr(t, env, d - 1)} | 1))"
        if self.panics and c < 0.65:
            return f"({a} {r.choice(['<<', '>>'])} {self.expr(r.choice(['int', 'int8', 'int32']), env, d - 2)})"
        if c < 0.75:
            return f"({a} {r.choice(['<<', '>>'])} ({self.expr(r.choice(['uint', 'uint8', 'uint32']), env, d - 2)} % 70))"
        if c < 0.87:
            u = r.choice(TYPES + FLOATS)
            return f"{t}({self.expr(u, env, d - 1)})"
        if c < 0.93:
            return f"({r.choice('-^')}{a})"
        fs = [f for f in self.funcs if f[2] == [t]]
        if fs:
            return self.call(r.choice(fs), env, d)
        return a

    def cond(self, env, d):
        r = self.r
        c = r.random()
        if d > 0 and c < 0.3:
            return f"({self.cond(env, d - 1)} {r.choice(['&&', '||'])} {self.cond(env, d - 1)})"
        if d > 0 and c < 0.4:
            return f"!{self.cond(env, d - 1)}"
        if r.random() < 0.1:
            t = r.choice(list(self.aggs))
            ps = self.places(env, t)
            if len(ps) > 1:
                return f"({r.choice(ps)} {r.choice(['==', '!='])} {r.choice(ps)})"
        t = self.number()
        return f"({self.expr(t, env, 2)} {r.choice(['<', '<=', '>', '>=', '==', '!='])} {self.right(t, env, 2)})"

    def block(self, env, d, loop, ret, ind):
        env = dict(env)
        out = []
        pad = "\t" * ind
        for _ in range(self.r.randint(1, 4)):
            c = self.r.random()
            mut = {v: t for v, t in env.items() if not v.startswith(("i", "glob"))}
            many = [f for f in self.funcs if len(f[2]) > 1]
            if c < 0.06 and many:
                f = self.r.choice(many)
                vs = [self.name() for _ in f[2]]
                out += [f"{pad}{', '.join(vs)} := {self.call(f, env, 3)}", f"{pad}{', '.join('_' for _ in vs)} = {', '.join(vs)}"]
                env.update(zip(vs, f[2]))
            elif c < 0.3 or not mut:
                t = self.any()
                v = self.name()
                out += [f"{pad}var {v} {t} = {self.value(t, env, 3)}", f"{pad}_ = {v}"]
                env[v] = t
            elif c < 0.6 or d <= 0:
                t = self.any()
                ps = self.places(mut, t)
                if not ps:
                    continue
                if self.r.random() < 0.2:
                    out.append(f"{pad}{self.r.choice(ps)}, {self.r.choice(ps)} = {self.value(t, env, 2)}, {self.value(t, env, 2)}")
                    continue
                op = "=" if t in self.aggs else self.r.choice(["=", "+=", "-=", "*=", "/="] if t in FLOATS else ["=", "+=", "-=", "*=", "^=", "|=", "&="])
                out.append(f"{pad}{self.r.choice(ps)} {op} {self.value(t, env, 3)}")
            elif c < 0.75:
                out += [f"{pad}if {self.cond(env, 2)} {{"] + self.block(env, d - 1, loop, ret, ind + 1)
                if self.r.random() < 0.6:
                    out += [f"{pad}}} else {{"] + self.block(env, d - 1, loop, ret, ind + 1)
                out.append(pad + "}")
            elif c < 0.88:
                i = self.name("i")
                e2 = dict(env)
                e2[i] = "int"
                label = self.name("L")
                inner = self.block(e2, d - 1, (loop or []) + [label], ret, ind + 1)
                if any(f" {label} " in l for l in inner):
                    out.append(f"{pad[1:]}{label}:")
                out += [f"{pad}for {i} := 0; {i} < {self.r.randint(1, 6)}; {i}++ {{"] + inner + [pad + "}"]
            elif c < 0.91:
                # Back to a label up to three times, or forward over a block.
                label, i = self.name("G"), self.name("i")
                if self.r.random() < 0.5:
                    out += [f"{pad}{i} := 0", f"{pad[1:]}{label}:", f"{pad}{{"] + self.block(env, d - 1, loop, ret, ind + 1)
                    out += [f"{pad}}}", f"{pad}{i}++", f"{pad}if {i} < 4 && {self.cond(env, 2)} {{ goto {label} }}"]
                    env[i] = "int"
                else:
                    inner = self.block(env, d - 1, loop, ret, ind + 1)
                    at = self.r.randint(0, 1)
                    jump = f"{pad}\tif {self.cond(env, 2)} {{ goto {label} }}"
                    out += [f"{pad}{{"] + ([jump] + inner if at else inner + [jump]) + self.block(env, d - 1, loop, ret, ind + 1) + [pad + "}", f"{pad[1:]}{label}:"]
            elif c < 0.96:
                t = self.r.choice(TYPES)
                out.append(f"{pad}switch {self.expr(t, env, 2)} & 3 {{")
                for k in range(self.r.randint(1, 3)):
                    out += [f"{pad}case {k}:"] + self.block(env, d - 1, loop, ret, ind + 1)
                    if self.r.random() < 0.3:
                        out.append(f"{pad}\tfallthrough")
                out += [f"{pad}default:"] + self.block(env, d - 1, loop, ret, ind + 1) + [pad + "}"]
            elif loop:
                to = self.r.choice(loop) if self.r.random() < 0.4 else ""
                out.append(f"{pad}if {self.cond(env, 1)} {{ {self.r.choice(['break', 'continue'])} {to} }}")
            elif self.panics and self.r.random() < 0.3:
                out.append(f"{pad}if {self.cond(env, 1)} {{ panic({self.r.choice([chr(34) + 'stop' + chr(34), self.leaf(self.r.choice(['int', 'uint8', 'int64', 'float64', 'float32']))])}) }}")
            elif ret:
                out.append(f"{pad}if {self.cond(env, 1)} {{ return {', '.join(self.value(t, env, 2) for t in ret)} }}")
        return out

    def program(self):
        out = ["package main", ""] + self.types() + [f"func id_{t}(x {t}) {t} {{ return x }}" for t in TYPES + FLOATS] + [""]
        self.globs = {}
        for _ in range(self.r.randint(0, 4)):
            g, t = self.name("glob"), self.any()
            out.append(f"var {g} {t} = {self.value(t, self.globs, 2)}")
            self.globs[g] = t
        for _ in range(self.r.randint(1, 4)):
            f = self.name("f")
            rec = self.r.random() < 0.3
            ps = [self.any() for _ in range(self.r.choice([1, 2, 3, 4, 9, 12]))]
            ts = [self.any() for _ in range(self.r.choice([1, 1, 1, 2, 3]))]
            if rec:
                ps = ["int"] + ps
            params = {f"p{k}": p for k, p in enumerate(ps)}
            env = dict(self.globs, **params)
            names = f"({', '.join(ts)})" if len(ts) > 1 else ts[0]
            out.append(f"func {f}({', '.join(f'{n} {p}' for n, p in params.items())}) {names} {{")
            if rec:
                env["i_depth"] = env.pop("p0")  # nothing assigns a name with i
                out[-1] = out[-1].replace("(p0 int", "(i_depth int", 1)
            out += self.block(env, 3, [], ts, 1)
            if rec:
                rs = [self.name() for _ in ts]
                args = ["i_depth-1"] + [self.value(p, env, 1) for p in ps[1:]]
                out += ["\tif i_depth > 0 {", f"\t\t{', '.join(rs)} := {f}({', '.join(args)})"]
                out += [f"\t\treturn {', '.join(self.value(t, dict(env, **dict(zip(rs, ts))), 1) for t in ts)}" if self.r.random() < 0.3 else f"\t\treturn {', '.join(rs)}", "\t}"]
                if "return " + ", ".join(rs) not in out[-2]:
                    out.insert(-2, f"\t\t{', '.join('_' for _ in rs)} = {', '.join(rs)}")
            out += [f"\treturn {', '.join(self.value(t, env, 3) for t in ts)}", "}", ""]
            self.funcs.append((f, ps, ts, rec))
        out.append("func main() {")
        for f in self.funcs:
            for _ in range(3):
                if self.globs and self.r.random() < 0.6:
                    ps = [(p, t) for t in TYPES + FLOATS + list(self.aggs) for p in self.places(self.globs, t)]
                    p, t = self.r.choice(ps)
                    out.append(f"\t{p} = {self.value(t, self.globs, 2)}")
                args = [self.value(p, {}, 1) if p in self.aggs else self.const(p) for p in f[1]]
                if f[3]:
                    args[0] = str(self.r.randint(0, 6))
                vs = [self.name() for _ in f[2]]
                out.append(f"\t{', '.join(vs)} := {f[0]}({', '.join(args)})")
                for v, t in zip(vs, f[2]):
                    shown = [p for u in TYPES + FLOATS for p in self.places({v: t}, u)]
                    out.append(f"\tprintln({', '.join(shown[:12])})" if shown else f"\t_ = {v}")
        return "\n".join(out + ["}", ""])


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--count", type=int, default=100)
    ap.add_argument("--seed", type=int, default=1)
    ap.add_argument("--keep", default="")
    a = ap.parse_args()
    bad = skipped = stopped = order = 0
    with tempfile.TemporaryDirectory(prefix="zg_fuzz_") as tmp:
        src, out, ref = Path(tmp) / "a.go", Path(tmp) / "a.out", Path(tmp) / "ref"
        for seed in range(a.seed, a.seed + a.count):
            src.write_text(Gen(seed).program())
            if subprocess.run(["go", "build", "-o", str(ref), str(src)], capture_output=True).returncode != 0:
                skipped += 1  # a constant expression that Go refuses
                continue
            want = subprocess.run([str(ref)], capture_output=True, timeout=20)
            stopped += want.returncode == 2
            for target in ("linux-amd64", "linux-riscv64"):
                why = ""
                try:
                    b = subprocess.run([str(ROOT / "bin/zerogo"), "build", "--high-mir", f"--target={target}", "-o", str(out), str(src)], capture_output=True, text=True, timeout=120)
                    if b.returncode != 0:
                        why = "refused: " + next((l for l in (b.stderr + b.stdout).splitlines() if "failed" in l or "error" in l), b.stderr[:200])
                    elif target == "linux-amd64":
                        got = subprocess.run([str(out)], capture_output=True, timeout=20)
                        err = want.stderr
                        if want.returncode == 2 and got.stderr.endswith(b"\n\n"):
                            err = err[: len(got.stderr)]
                        if (got.returncode, got.stderr) != (want.returncode, err):
                            why = "another output"
                            # Two runtime errors in one expression: Go does not say which is first.
                            stop = b"panic: runtime error: "
                            if got.returncode == want.returncode == 2 and stop in got.stderr and got.stderr.split(stop)[0] == want.stderr.split(stop)[0] and stop in want.stderr:
                                why = ""
                                order += 1
                except subprocess.TimeoutExpired:
                    why = "timeout"
                if why:
                    bad += 1
                    print(f"seed {seed} {target}: {why[:230]}")
                    if a.keep:
                        Path(a.keep).mkdir(parents=True, exist_ok=True)
                        (Path(a.keep) / f"{seed}.go").write_text(src.read_text())
    print(f"programs={a.count - skipped} skipped={skipped} panics={stopped} other_first_error={order} failures={bad}")
    return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main())
