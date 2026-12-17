#!/usr/bin/env python3
"""Random Go programs with objects through High-MIR, compared with `go run`.

The programs have lists, trees of slices, appends, parts of slices, copies, texts, pointers to
variables and fields, and the ways of package unsafe: the address of a field, the data of a slice,
and an address that was a number. Variables of the program keep some objects and drop others, so
a place that is used again too early changes the output. The programs do not print the capacity
after append, because Go does not promise it. The loops have bounds, so most
programs need no heap. A program that has no place without one is built again with --heap=64M.
"""

import argparse
import concurrent.futures
import random
import subprocess
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent

HEAD = """package main

import "unsafe"

type node struct {
	v    int
	next *node
	data []int
	name string
}

type pair struct {
	a, b *node
	s    []int
}

var (
	keep  *node
	part  []int
	both  pair
	words []string
	sum   int
)

var _ = unsafe.Pointer(nil)

// room is all that Go promises about the capacity after append: it is at least the length.
// Go chooses the capacity itself, and it gives a buffer on the stack to a slice that stays.
func room(s []int) int {
	if cap(s) >= len(s) {
		return 1
	}
	return 0
}

func total(s []int) (t int) {
	for i, x := range s {
		t += x * (i + 1)
	}
	return
}

func walk(n *node) (t int) {
	for i := 0; n != nil && i < 20; i++ {
		t = t*3 + n.v + total(n.data) + len(n.name)
		n = n.next
	}
	return
}
"""


class Gen:
    def __init__(self, seed):
        self.r = random.Random(seed)
        self.n = 0
        self.funcs = []

    def name(self, p):
        self.n += 1
        return f"{p}{self.n}"

    def pick(self, env, kind):
        vs = [v for v, k in env.items() if k == kind]
        return self.r.choice(vs) if vs else None

    def num(self, env):
        r = self.r
        c = r.random()
        v = self.pick(env, "int")
        s = self.pick(env, "slice")
        n = self.pick(env, "node")
        if c < 0.35 and v:
            return v
        if c < 0.5 and s:
            return r.choice([f"len({s})", f"room({s})", f"total({s})"])
        if c < 0.65 and n:
            return r.choice([f"{n}.v", f"walk({n})", f"len({n}.data)", f"len({n}.name)"])
        if c < 0.75 and v:
            return f"({v}*{r.randint(2, 5)} + {r.randint(0, 9)})"
        return str(r.randint(0, 20))

    def node(self, env):
        r = self.r
        n = self.pick(env, "node")
        c = r.random()
        if n and c < 0.35:
            return n
        if c < 0.42:
            return r.choice(["keep", "both.a", "both.b"]) if n is None else f"orNew({r.choice(['keep', 'both.a', 'both.b', n + '.next'])})"
        fs = [f for f, k in self.funcs if k == "node"]
        if fs and c < 0.55:
            return f"{r.choice(fs)}({self.num(env)}%7, {self.slice(env)}, {n or 'nil'})"
        parts = [f"v: {self.num(env)}"]
        if r.random() < 0.5:
            parts.append(f"next: {n or 'keep'}")
        if r.random() < 0.5:
            parts.append(f"data: {self.slice(env)}")
        if r.random() < 0.4:
            parts.append(f"name: {self.text(env)}")
        return f"&node{{{', '.join(parts)}}}"

    def slice(self, env):
        r = self.r
        s = self.pick(env, "slice")
        n = self.pick(env, "node")
        c = r.random()
        if s and c < 0.3:
            return s
        if s and c < 0.45:
            return r.choice([f"{s}[len({s})/2:]", f"{s}[:len({s})/2]", f"{s}[:len({s}):len({s})]"])
        if n and c < 0.55:
            return f"{n}.data"
        if s and c < 0.75:
            return f"append({s}, {', '.join(self.num(env) for _ in range(r.randint(1, 3)))})"
        if s and c < 0.8:
            return f"append({s}[:len({s})/2], {s}...)"
        if c < 0.9:
            return f"make([]int, {r.randint(0, 4)}, {r.randint(4, 9)})"
        return f"[]int{{{', '.join(self.num(env) for _ in range(r.randint(0, 4)))}}}"

    def text(self, env):
        r = self.r
        t = self.pick(env, "text")
        c = r.random()
        if t and c < 0.3:
            return t
        if t and c < 0.5:
            return f"({t}[:len({t})/2] + {r.choice(['\"x\"', '\"йо\"', t])})"
        if t and c < 0.6:
            return f"string([]byte({t}))"
        return r.choice(['"a"', '"bcd"', '"жук"', '""', '"longer text"'])

    def block(self, env, d, ind, loops):
        r = self.r
        env = dict(env)
        pad = "\t" * ind
        out = []
        for _ in range(r.randint(2, 6)):
            c = r.random()
            s, n, v, t = (self.pick(env, k) for k in ("slice", "node", "int", "text"))
            if c < 0.12:
                x = self.name("n")
                out += [f"{pad}{x} := {self.node(env)}", f"{pad}_ = {x}"]
                out.append(f"{pad}if {x} == nil {{ {x} = new(node) }}")
                env[x] = "node"
            elif c < 0.24:
                x = self.name("s")
                out += [f"{pad}{x} := {self.slice(env)}", f"{pad}_ = {x}"]
                env[x] = "slice"
            elif c < 0.3:
                x = self.name("t")
                out += [f"{pad}{x} := {self.text(env)}", f"{pad}_ = {x}"]
                env[x] = "text"
            elif c < 0.36:
                x = self.name("v")
                out += [f"{pad}{x} := {self.num(env)}", f"{pad}_ = {x}"]
                env[x] = "int"
            elif c < 0.46:
                out.append(pad + r.choice([f"keep = {self.node(env)}", f"part = {self.slice(env)}", f"both = pair{{{self.node(env)}, {n or 'nil'}, {self.slice(env)}}}", "keep = nil", "both.a = both.b", f"both.s = {self.slice(env)}", f"words = append(words[:len(words)%4], {self.text(env)})"]))
            elif c < 0.56 and n:
                out.append(pad + r.choice([f"{n}.v += {self.num(env)}", f"{n}.data = {self.slice(env)}", f"{n}.next = {r.choice(['nil', 'keep', n + '.next'])}", f"{n}.name = {self.text(env)}", f"{n}.data = append({n}.data[:len({n}.data)%5], {self.num(env)})"]))
            elif c < 0.64 and s:
                out.append(pad + r.choice([f"if len({s}) > 0 {{ {s}[{self.num(env)}%len({s})] = {self.num(env)} }}", f"{s} = {self.slice(env)}", f"sum += copy({s}, {self.slice(env)})", f"{s} = append({s}[:len({s})%6], {self.num(env)})"]))
            elif c < 0.7 and v:
                p = self.name("ptr")
                out += [f"{pad}{p} := &{v}", f"{pad}*{p} += {self.num(env)}"]
            elif c < 0.8:
                out += [pad + l for l in self.unsafe(env, n, s)]
            elif c < 0.88 and d > 0 and loops > 0:
                i = self.name("i")
                e2 = dict(env, **{i: "int"})
                body = self.block(e2, d - 1, ind + 1, loops - 1)
                # The counter itself stays as it is: &i and i += would change the number of rounds.
                body = [f"{pad}\t{i} := {i}", f"{pad}\t_ = {i}"] + body
                out += [f"{pad}for {i} := 0; {i} < {r.randint(1, 6)}; {i}++ {{"] + body + [pad + "}"]
            elif d > 0:
                out += [f"{pad}if {self.num(env)}%{r.randint(2, 4)} == 0 {{"] + self.block(env, d - 1, ind + 1, loops)
                if r.random() < 0.5:
                    out += [f"{pad}}} else {{"] + self.block(env, d - 1, ind + 1, loops)
                out.append(pad + "}")
            if r.random() < 0.3:
                out.append(f"{pad}sum = sum%1000003*7 + {self.num(env)}")
        return out

    def unsafe(self, env, n, s):
        r = self.r
        k = r.random()
        if n and k < 0.3:
            return [f"sum += int(*(*int32)(unsafe.Pointer(&{n}.v)))"]
        if n and k < 0.5:
            u = self.name("u")
            return [f"{u} := uintptr(unsafe.Pointer({n}))", f"sum += (*node)(unsafe.Pointer({u})).v"]
        if n and k < 0.65:
            return [f"if q := *(**node)(unsafe.Pointer(&{n}.next)); q != nil {{ sum += q.v; both.b = q }}"]
        if s and k < 0.85:
            return [f"if len({s}) > 1 {{ sum += *(*int)(unsafe.Add(unsafe.Pointer(unsafe.SliceData({s})), 8)) }}"]
        if s:
            return [f"if len({s}) > 0 {{ part = unsafe.Slice(&{s}[0], len({s})) }}"]
        return []

    def program(self):
        r = self.r
        out = [HEAD, "func orNew(n *node) *node {\n\tif n == nil {\n\t\treturn &node{v: 1}\n\t}\n\treturn n\n}\n"]
        for _ in range(r.randint(0, 3)):
            f = self.name("f")
            env = {"p0": "int", "p1": "slice", "p2": "node"}
            out.append(f"func {f}(p0 int, p1 []int, p2 *node) *node {{\n\tif p2 == nil {{ p2 = new(node) }}")
            body = self.block(env, 1, 1, 1)
            out += body + [f"\treturn {self.node(env)}", "}", ""]
            self.funcs.append((f, "node"))
        out.append("func main() {")
        for _ in range(r.randint(2, 4)):
            out += ["\t{"] + self.block({}, 2, 2, 2) + ["\t}", "\tprintln(sum, walk(keep), total(part), room(part), walk(both.a), walk(both.b), total(both.s), len(words))", "\tfor _, w := range words {", "\t\tprint(w, \" \")", "\t}", "\tprintln()"]
        return "\n".join(out + ["}", ""])


def one(seed, a):
    """Builds and runs the program of `seed`; returns (skipped, panics, heap, why)."""
    with tempfile.TemporaryDirectory(prefix="zg_memory_", dir=a.work) as tmp:
        src, out, ref = Path(tmp) / "a.go", Path(tmp) / "a.out", Path(tmp) / "ref"
        src.write_text(Gen(seed).program())
        if subprocess.run(["go", "build", "-o", str(ref), str(src)], capture_output=True).returncode != 0:
            return 1, 0, 0, ""
        want = subprocess.run([str(ref)], capture_output=True, timeout=20)
        heap = 0
        for target in a.targets.split(","):
            why = ""
            cmd = [str(ROOT / "bin/zerogo"), "build", "--high-mir", f"--target={target}", "-o", str(out), str(src)]
            try:
                b = subprocess.run(cmd, capture_output=True, text=True, timeout=240)
                if b.returncode != 0 and "without a heap" in b.stderr:
                    heap += target == "linux-amd64"
                    b = subprocess.run(cmd[:3] + ["--heap=64M"] + cmd[3:], capture_output=True, text=True, timeout=240)
                if b.returncode != 0:
                    why = "refused: " + b.stderr[:300]
                elif target == "linux-amd64":
                    got = subprocess.run([str(out)], capture_output=True, timeout=20)
                    end = len(got.stderr) if want.returncode == 2 else len(want.stderr) + 1
                    if got.returncode != want.returncode or got.stderr != want.stderr[:end]:
                        why = f"status {got.returncode} instead of {want.returncode}, or another output"
            except subprocess.TimeoutExpired:
                why = "timeout"
            if why:
                if a.keep:
                    Path(a.keep).mkdir(parents=True, exist_ok=True)
                    (Path(a.keep) / f"{seed}.go").write_text(src.read_text())
                return 0, int(want.returncode == 2), heap, f"{target}: {why}"
        return 0, int(want.returncode == 2), heap, ""


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--count", type=int, default=100)
    ap.add_argument("--seed", type=int, default=1)
    ap.add_argument("--keep", default="")
    ap.add_argument("--work", default=".", help="folder for the temporary files")
    ap.add_argument("--targets", default="linux-amd64,linux-riscv64")
    ap.add_argument("--jobs", type=int, default=1, help="programs at the same time")
    a = ap.parse_args()
    bad = skipped = stopped = heap = 0
    with concurrent.futures.ThreadPoolExecutor(max_workers=max(1, a.jobs)) as pool:
        runs = {pool.submit(one, seed, a): seed for seed in range(a.seed, a.seed + a.count)}
        for done in concurrent.futures.as_completed(runs):
            sk, pa, he, why = done.result()
            skipped += sk
            stopped += pa
            heap += he
            if why:
                bad += 1
                print(f"seed {runs[done]} {why}", flush=True)
    print(f"programs={a.count} skipped={skipped} panics={stopped} need a heap={heap} failures={bad}")
    return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main())
