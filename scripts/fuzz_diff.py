#!/usr/bin/env python3
"""
ZeroGo Differential Fuzzer (Roadmap 15.4).

Generates deterministic, seeded random valid Go programs exercising combinations
of arithmetic/bitwise/shifts, floats, control flow (if/switch/fallthrough/for),
multiple & named returns, defer/panic/recover, closures, slices, maps, structs,
methods, interfaces, type assertions/switches, and strings — then compares
`zerogo build` + run against official `go run` (stdout + exit code).

Usage:
  python3 scripts/fuzz_diff.py --count 100 --seed 42 --jobs 8
  python3 scripts/fuzz_diff.py --seed 42 --case 17 --keep /tmp/repro.go
"""

from __future__ import annotations

import argparse
import concurrent.futures
import os
import random
import shutil
import subprocess
import sys
import tempfile
import time
from dataclasses import dataclass
from typing import List, Optional, Tuple


# ---------------------------------------------------------------------------
# Deterministic random valid Go program generator
# ---------------------------------------------------------------------------

INT_OPS = ["+", "-", "*", "&", "|", "^"]


class GoProgGen:
    def __init__(self, rng: random.Random, idx: int) -> None:
        self.rng = rng
        self.idx = idx
        self.lines: List[str] = []
        self.helpers: List[str] = []
        self.var_seq = 0
        self.fn_seq = 0

    def fresh(self, prefix: str = "v") -> str:
        self.var_seq += 1
        return f"{prefix}{self.var_seq}"

    def fresh_fn(self, prefix: str = "fn") -> str:
        self.fn_seq += 1
        return f"{prefix}{self.fn_seq}"

    def rand_int_lit(self) -> str:
        return str(self.rng.choice([-1000, -17, -1, 0, 1, 2, 3, 7, 13, 42, 255, 1024]))

    def rand_expr(self, vars_int: List[str], depth: int = 0) -> str:
        if depth >= 2 or (depth > 0 and self.rng.random() < 0.45):
            if vars_int and self.rng.random() < 0.7:
                return self.rng.choice(vars_int)
            return self.rand_int_lit()
        kind = self.rng.randint(0, 4)
        a = self.rand_expr(vars_int, depth + 1)
        b = self.rand_expr(vars_int, depth + 1)
        if kind == 0:
            op = self.rng.choice(INT_OPS)
            return f"({a} {op} {b})"
        elif kind == 1:
            # Safe non-zero divisor (avoid div by 0 and MIN_INT/-1)
            d = self.rng.choice([2, 3, 5, 7, 11, 13, -3, -7])
            op = self.rng.choice(["/", "%"])
            return f"({a} {op} {d})"
        elif kind == 2:
            sh = self.rng.randint(0, 7)
            op = self.rng.choice(["<<", ">>"])
            return f"({a} {op} {sh})"
        elif kind == 3:
            # Unsigned bit-clear / shift (use typed int() wrapper so negative consts convert cleanly)
            sh = self.rng.randint(0, 5)
            va = self.rng.choice(vars_int) if vars_int else "0"
            vb = self.rng.choice(vars_int) if vars_int else "1"
            return f"int((uint32({va}) &^ uint32({vb})) >> {sh})"
        else:
            return f"(-({a}))"

    def gen_arith_block(self) -> str:
        fn = self.fresh_fn("arith")
        vs = [self.fresh("a") for _ in range(4)]
        body = [f"func {fn}(seed int) int {{"]
        for i, v in enumerate(vs):
            body.append(f"\t{v} := seed + {self.rng.randint(-50, 50) + i * 7}")
        for _ in range(self.rng.randint(3, 6)):
            lhs = self.rng.choice(vs)
            rhs = self.rand_expr(vs)
            body.append(f"\t{lhs} = {rhs}")
        # Narrow integer wrap-around
        u1 = self.fresh("u")
        body.append(f"\t{u1} := uint16({vs[0]}) * uint16({vs[1]} | 1)")
        body.append(f"\treturn {vs[0]} ^ {vs[1]} ^ {vs[2]} ^ {vs[3]} ^ int({u1})")
        body.append("}")
        self.helpers.append("\n".join(body))
        return fn

    def gen_control_flow_block(self) -> str:
        fn = self.fresh_fn("ctrl")
        limit = self.rng.randint(4, 14)
        cut = self.rng.randint(2, limit)
        body = [
            f"func {fn}(n int) int {{",
            "\tacc := 0",
            f"\tfor i := 0; i < {limit}; i++ {{",
            "\t\tx := (n + i*3) % 5",
            "\t\tif x < 0 { x = -x }",
            "\t\tswitch x {",
            "\t\tcase 0:",
            "\t\t\tacc += i * 2",
            "\t\t\tfallthrough",
            "\t\tcase 1:",
            "\t\t\tacc += 7",
            "\t\tcase 2, 3:",
            "\t\t\tif i == " + str(cut) + " {",
            "\t\t\t\tcontinue",
            "\t\t\t}",
            "\t\t\tacc -= i",
            "\t\tdefault:",
            "\t\t\tacc ^= (i << 2) + 1",
            "\t\t}",
            "\t\tswitch {",
            "\t\tcase acc > 50:",
            "\t\t\tacc -= 19",
            "\t\tcase acc < -50:",
            "\t\t\tacc += 23",
            "\t\t}",
            "\t}",
            "\treturn acc",
            "}",
        ]
        self.helpers.append("\n".join(body))
        return fn

    def gen_defer_recover_block(self) -> str:
        fn = self.fresh_fn("defrec")
        delta1 = self.rng.randint(1, 20)
        delta2 = self.rng.randint(1, 20)
        should_panic = self.rng.choice([True, False])
        body = [
            f"func {fn}(x int) (res int) {{",
            "\tres = x",
            f"\tdefer func() {{ res += {delta1} }}()",
            "\tdefer func() {",
            "\t\tif r := recover(); r != nil {",
            "\t\t\tif s, ok := r.(string); ok {",
            "\t\t\t\tres += len(s)",
            "\t\t\t} else if n, ok := r.(int); ok {",
            "\t\t\t\tres += n",
            "\t\t\t}",
            "\t\t}",
            "\t}()",
            f"\tdefer func(k int) {{ res ^= k }}({delta2})",
        ]
        if should_panic:
            if self.rng.choice([True, False]):
                body.append('\tpanic("boom-fuzz")')
            else:
                body.append(f"\tpanic({self.rng.randint(10, 99)})")
        else:
            body.append("\tres *= 3")
        body.append("\treturn")
        body.append("}")
        self.helpers.append("\n".join(body))
        return fn

    def gen_closure_multi_block(self) -> str:
        fn = self.fresh_fn("clos")
        step = self.rng.randint(2, 9)
        iters = self.rng.randint(3, 8)
        body = [
            f"func {fn}(base int) (int, int) {{",
            "\tsum := base",
            "\tcnt := 0",
            "\tinc := func(d int) int {",
            "\t\tsum += d",
            "\t\tcnt++",
            "\t\treturn sum",
            "\t}",
            "\tlast := 0",
            f"\tfor i := 0; i < {iters}; i++ {{",
            f"\t\tlast = inc(i*{step} + 1)",
            "\t}",
            "\treturn last, cnt",
            "}",
        ]
        self.helpers.append("\n".join(body))
        return fn

    def gen_slice_map_block(self) -> str:
        fn = self.fresh_fn("slmap")
        n = self.rng.randint(4, 10)
        body = [
            f"func {fn}(seed int) int {{",
            f"\ts := make([]int, 0, {n // 2 + 1})",
            f"\tfor i := 0; i < {n}; i++ {{",
            "\t\ts = append(s, (seed+i*11)%97)",
            "\t}",
            "\tcp := make([]int, len(s))",
            "\tcopy(cp, s)",
            "\tsub := cp[1 : len(cp)-1]",
            "\tm := make(map[int]int)",
            "\tfor i, v := range sub {",
            "\t\tm[i*2] = v + i",
            "\t}",
            "\tdelete(m, 2)",
            "\tsm := map[string]int{\"alpha\": seed, \"beta\": len(sub)}",
            "\tsm[\"gamma\"] = sm[\"alpha\"] + sm[\"beta\"]",
            "\tdelete(sm, \"alpha\")",
            "\tacc := len(m)*100 + len(sm)*10",
            "\tfor i := 0; i < len(sub); i++ {",
            "\t\tif v, ok := m[i*2]; ok {",
            "\t\t\tacc += v",
            "\t\t} else {",
            "\t\t\tacc -= 1",
            "\t\t}",
            "\t}",
            "\tacc += sm[\"gamma\"] + sm[\"missing\"]",
            "\treturn acc",
            "}",
        ]
        self.helpers.append("\n".join(body))
        return fn

    def gen_struct_iface_block(self) -> str:
        tid = self.fn_seq + 1
        fn = self.fresh_fn("iface")
        sn1 = f"BoxA{tid}"
        sn2 = f"BoxB{tid}"
        iname = f"Eval{tid}"
        body = [
            f"type {iname} interface {{ Eval(int) int }}",
            f"type {sn1} struct {{ k int; tag string }}",
            f"func (b {sn1}) Eval(x int) int {{ return b.k*x + len(b.tag) }}",
            f"type {sn2} struct {{ bias int }}",
            f"func (b *{sn2}) Eval(x int) int {{ b.bias += x; return b.bias }}",
            f"func {fn}(x int) int {{",
            f"\ta := {sn1}{{k: {self.rng.randint(2, 7)}, tag: \"zg\"}}",
            f"\tb := &{sn2}{{bias: {self.rng.randint(1, 20)}}}",
            f"\titems := []{iname}{{a, b}}",
            "\tacc := 0",
            "\tfor _, it := range items {",
            "\t\tacc += it.Eval(x)",
            "\t\tswitch v := it.(type) {",
            f"\t\tcase {sn1}:",
            "\t\t\tacc += v.k",
            f"\t\tcase *{sn2}:",
            "\t\t\tacc += v.bias",
            "\t\t}",
            "\t}",
            "\treturn acc",
            "}",
        ]
        self.helpers.append("\n".join(body))
        return fn

    def gen_float_string_block(self) -> str:
        fn = self.fresh_fn("fltstr")
        f1 = self.rng.choice(["1.5", "2.25", "-3.75", "0.5", "10.125"])
        f2 = self.rng.choice(["0.25", "1.25", "4.0", "-2.5"])
        s1 = self.rng.choice(["hello", "zerogo", "abc123", "fincore"])
        s2 = self.rng.choice(["world", "lang", "xyz", "42"])
        body = [
            f"func {fn}(n int) int {{",
            f"\tf := float64(n)*{f1} + {f2}",
            "\tg := float32(f) * float32(1.5)",
            "\tacc := int(f) + int(g)",
            f"\ts := \"{s1}\" + \"-\" + \"{s2}\"",
            "\tfor i, r := range s {",
            "\t\tacc += int(r) * (i + 1)",
            "\t}",
            "\tif s[:2] < s[2:] {",
            "\t\tacc += 17",
            "\t}",
            "\treturn acc",
            "}",
        ]
        self.helpers.append("\n".join(body))
        return fn

    def gen_generic_block(self) -> str:
        fn = self.fresh_fn("gen")
        gfn = self.fresh_fn("gsum")
        box_ty = self.fresh_fn("Box")
        k1 = self.rng.randint(1, 15)
        k2 = self.rng.randint(-10, 20)
        body = [
            f"type {box_ty}[T any] struct {{ v T }}",
            f"func (b {box_ty}[T]) Get() T {{ return b.v }}",
            f"func {gfn}[T ~int | ~int64](a, b T) T {{ return a + b + T({k1}) }}",
            f"func {fn}(seed int) int {{",
            f"\tb1 := {box_ty}[int]{{v: seed + {k2}}}",
            f"\tb2 := {box_ty}[int64]{{v: int64(seed * 3)}}",
            f"\tr1 := {gfn}(b1.Get(), {k1})",
            f"\tr2 := int({gfn}(b2.Get(), int64({k2})))",
            f"\treturn r1 ^ r2",
            "}",
        ]
        self.helpers.append("\n".join(body))
        return fn

    def gen_chan_go_block(self) -> str:
        fn = self.fresh_fn("chg")
        n = self.rng.randint(3, 6)
        mul = self.rng.randint(2, 7)
        body = [
            f"func {fn}(seed int) int {{",
            f"\tch := make(chan int, {n})",
            f"\tfor i := 0; i < {n}; i++ {{",
            f"\t\tgo func(k int) {{",
            f"\t\t\tch <- (k*{mul} + seed)",
            f"\t\t}}(i)",
            f"\t}}",
            f"\tsum := 0",
            f"\tfor i := 0; i < {n}; i++ {{",
            f"\t\tsum += <-ch",
            f"\t}}",
            f"\t// Non-blocking select with default on empty channel",
            f"\tselect {{",
            f"\tcase x := <-ch:",
            f"\t\tsum += x",
            f"\tdefault:",
            f"\t\tsum ^= {mul}",
            f"\t}}",
            f"\treturn sum",
            "}",
        ]
        self.helpers.append("\n".join(body))
        return fn

    def gen_compound_map_block(self) -> str:
        fn = self.fresh_fn("cmap")
        d1 = self.rng.randint(1, 9)
        d2 = self.rng.randint(1, 9)
        body = [
            f"func {fn}(seed int) int {{",
            f"\tm := map[string]int{{\"a\": seed, \"b\": {d1}}}",
            f"\tm[\"a\"] += {d2}",
            f"\tm[\"b\"]++",
            f"\tm[\"c\"]--",
            f"\ta, b := m[\"a\"], m[\"b\"]",
            f"\ta, b = b, a + {d1}",
            f"\tsl := []int{{a, b, m[\"c\"]}}",
            f"\tsl[0] += sl[1]",
            f"\tsl[2]--",
            f"\tp := &sl[1]",
            f"\t*p += {d2}",
            f"\treturn sl[0] ^ sl[1] ^ sl[2] ^ m[\"a\"]",
            "}",
        ]
        self.helpers.append("\n".join(body))
        return fn

    def generate(self) -> str:
        # Pick 4..7 feature blocks per program for diverse cross-feature combinations
        generators = [
            self.gen_arith_block,
            self.gen_control_flow_block,
            self.gen_defer_recover_block,
            self.gen_closure_multi_block,
            self.gen_slice_map_block,
            self.gen_struct_iface_block,
            self.gen_float_string_block,
            self.gen_generic_block,
            self.gen_chan_go_block,
            self.gen_compound_map_block,
        ]
        k = self.rng.randint(4, 7)
        chosen = self.rng.sample(generators, k)
        seed_val = self.rng.randint(-100, 100)

        calls: List[str] = [f"\tseed := {seed_val}"]
        for gen in chosen:
            fn = gen()
            if fn.startswith("clos"):
                calls.append(f"\tr1_{fn}, r2_{fn} := {fn}(seed)")
                calls.append(f"\tprintln(\"{fn}:\", r1_{fn}, r2_{fn})")
                calls.append(f"\tseed = (seed ^ r1_{fn}) + r2_{fn}")
            else:
                calls.append(f"\tr_{fn} := {fn}(seed)")
                calls.append(f"\tprintln(\"{fn}:\", r_{fn})")
                calls.append(f"\tseed = (seed ^ r_{fn}) + 1")
        calls.append('\tprintln("final:", seed)')

        out = ["package main", ""]
        out.extend(self.helpers)
        out.append("")
        out.append("func main() {")
        out.extend(calls)
        out.append("}")
        return "\n".join(out) + "\n"


@dataclass
class CaseResult:
    case_id: int
    ok: bool
    stage: str  # PASS, ZG_BUILD_FAIL, GO_RUN_FAIL, ZG_RUN_FAIL, DIFF_MISMATCH
    detail: str
    elapsed_ms: int
    src: str


def run_case(case_id: int, base_seed: int, zerogo: str, timeout: float) -> CaseResult:
    t0 = time.monotonic()
    rng = random.Random((base_seed * 1000003) ^ (case_id * 9176 + 17))
    src = GoProgGen(rng, case_id).generate()

    td = tempfile.mkdtemp(prefix=f"zgo_fuzz_{case_id}_")
    try:
        go_file = os.path.join(td, "main.go")
        zg_bin = os.path.join(td, "prog")
        with open(go_file, "w", encoding="utf-8") as f:
            f.write(src)

        # 1. Official `go run`
        go_p = subprocess.run(
            ["go", "run", go_file],
            capture_output=True,
            text=True,
            timeout=timeout,
        )
        if go_p.returncode != 0:
            ms = int((time.monotonic() - t0) * 1000)
            return CaseResult(
                case_id, False, "GO_RUN_FAIL",
                f"go run rc={go_p.returncode}: {go_p.stderr.strip()[:300]}", ms, src
            )

        # 2. `zerogo build`
        zb_p = subprocess.run(
            [zerogo, "build", "-o", zg_bin, go_file],
            capture_output=True,
            text=True,
            timeout=timeout,
        )
        if zb_p.returncode != 0:
            ms = int((time.monotonic() - t0) * 1000)
            msg = (zb_p.stderr.strip() or zb_p.stdout.strip())[:300]
            return CaseResult(case_id, False, "ZG_BUILD_FAIL", f"rc={zb_p.returncode}: {msg}", ms, src)

        # 3. Run ZeroGo binary
        zr_p = subprocess.run(
            [zg_bin],
            capture_output=True,
            text=True,
            timeout=timeout,
        )
        ms = int((time.monotonic() - t0) * 1000)
        if zr_p.returncode != go_p.returncode:
            return CaseResult(
                case_id, False, "ZG_RUN_FAIL",
                f"exit code mismatch: go={go_p.returncode} zerogo={zr_p.returncode} stderr={zr_p.stderr.strip()[:200]}",
                ms, src
            )
        # Note: Go's builtin println writes to stderr while ZeroGo writes to stdout; compare combined output.
        go_combined = go_p.stdout + go_p.stderr
        zg_combined = zr_p.stdout + zr_p.stderr
        if zg_combined != go_combined:
            return CaseResult(
                case_id, False, "DIFF_MISMATCH",
                f"go={go_combined!r} zg={zg_combined!r}",
                ms, src
            )
        return CaseResult(case_id, True, "PASS", "", ms, src)
    except subprocess.TimeoutExpired as e:
        ms = int((time.monotonic() - t0) * 1000)
        return CaseResult(case_id, False, "TIMEOUT", str(e)[:200], ms, src)
    finally:
        shutil.rmtree(td, ignore_errors=True)


def main() -> int:
    ap = argparse.ArgumentParser(description="ZeroGo differential fuzzer vs `go run`")
    ap.add_argument("--zerogo", default="./bin/zerogo", help="Path to zerogo binary")
    ap.add_argument("--count", type=int, default=100, help="Number of random programs to test")
    ap.add_argument("--seed", type=int, default=42, help="Base PRNG seed")
    ap.add_argument("--jobs", type=int, default=8, help="Parallel workers")
    ap.add_argument("--timeout", type=float, default=15.0, help="Per-command timeout seconds")
    ap.add_argument("--case", type=int, default=-1, help="Run only a single case ID")
    ap.add_argument("--keep", default="", help="Write failing (or single --case) program to this path")
    ap.add_argument("--verbose", action="store_true")
    args = ap.parse_args()

    zerogo = os.path.abspath(args.zerogo)
    if not os.path.exists(zerogo):
        print(f"error: zerogo binary not found at {zerogo}", file=sys.stderr)
        return 2

    t0 = time.monotonic()
    case_ids = [args.case] if args.case >= 0 else list(range(args.count))

    results: List[CaseResult] = []
    with concurrent.futures.ThreadPoolExecutor(max_workers=args.jobs) as ex:
        futs = [ex.submit(run_case, cid, args.seed, zerogo, args.timeout) for cid in case_ids]
        for fut in concurrent.futures.as_completed(futs):
            r = fut.result()
            results.append(r)
            if args.verbose or not r.ok:
                print(f"[{r.stage:14s}] case={r.case_id:<4d} ({r.elapsed_ms}ms) {r.detail}")

    results.sort(key=lambda r: r.case_id)
    passed = sum(1 for r in results if r.ok)
    failed = [r for r in results if not r.ok]
    total_s = time.monotonic() - t0

    if args.keep:
        target = failed[0] if failed else (results[0] if results else None)
        if target is not None:
            with open(args.keep, "w", encoding="utf-8") as f:
                f.write(target.src)
            print(f"wrote case {target.case_id} to {args.keep}")

    print(f"\n=== ZeroGo Differential Fuzzer (seed={args.seed}) ===")
    print(f"Passed: {passed}/{len(results)} ({100.0 * passed / max(1, len(results)):.1f}%) in {total_s:.2f}s ({args.jobs} jobs)")
    if failed:
        by_stage = {}
        for r in failed:
            by_stage[r.stage] = by_stage.get(r.stage, 0) + 1
        print("Failures by stage:", by_stage)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
