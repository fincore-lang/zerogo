#!/usr/bin/env python3
"""Run Go's official $GOROOT/test/ conformance corpus through ZeroGo and print a Pareto failure map."""

import argparse
import collections
import concurrent.futures
import json
import os
import re
import shutil
import signal
import subprocess
import sys
import tempfile
import time
from pathlib import Path


ANSI_RE = re.compile(r"\x1b\[[0-9;]*m")
SKIP_IMPORTS = ('"C"', '"plugin"', '"testing"', '"runtime/cgo"', '"runtime/pprof"', '"runtime/trace"', '"go/')


def strip_ansi(s: str) -> str:
    return ANSI_RE.sub("", s)


def parse_directive(path: Path):
    """Return (mode, run_args, skip_reason) from the first directive line and build tags of a $GOROOT/test file."""
    try:
        text = path.read_text(encoding="utf-8", errors="replace")
    except OSError as e:
        return None, [], f"read-error:{e}"

    lines = text.splitlines()
    if not lines:
        return None, [], "empty"

    # Check build constraints in header
    for ln in lines[:20]:
        s = ln.strip()
        if s.startswith("//go:build "):
            expr = s[len("//go:build "):].strip()
            if "cgo" in expr and "!cgo" not in expr:
                return None, [], "build-tag:cgo"
            if any(bad in expr for bad in ("windows", "darwin", "plan9", "js", "wasip1", "386", "arm64", "ppc64", "s390x", "mips", "riscv64")):
                if "linux" not in expr and "amd64" not in expr and "!" not in expr:
                    return None, [], f"build-tag:{expr}"
        if s.startswith("package "):
            break

    first = lines[0].strip()
    if not first.startswith("//"):
        return None, [], "no-directive"
    parts = first[2:].strip().split()
    if not parts:
        return None, [], "empty-directive"
    mode = parts[0]
    if mode in ("skip", "go:build"):
        return None, [], f"directive:{mode}"
    run_args = []
    if mode == "run" and len(parts) > 1:
        # Skip tests requiring special gcflags/runtime env args we don't emulate
        if any(p.startswith("-") for p in parts[1:]):
            return None, [], "run-with-flags"
        run_args = parts[1:]

    if mode == "errorcheck" and len(parts) > 1:
        # Flags ask for optimizer diagnostics or another language version.
        return None, [], "errorcheck-with-flags"

    for bad_imp in SKIP_IMPORTS:
        if bad_imp in text:
            return None, [], f"import:{bad_imp.strip('\"')}"

    return mode, run_args, None


def normalize_error(stage: str, stderr: str) -> str:
    """Extract and normalize the primary diagnostic message for Pareto grouping."""
    clean = strip_ansi(stderr)
    for line in clean.splitlines():
        s = line.strip()
        if not s:
            continue
        if "error[" in s or "error:" in s or "fmir-validate:" in s or "zerogo:" in s:
            # Strip file:line:col prefix
            s = re.sub(r"^[^ ]+\.go:\d+:\d+:\s*", "", s)
            s = re.sub(r"^[^ ]+\.fc:\d+:\d+:\s*", "", s)
            # Normalize quoted identifiers/types/numbers so identical root causes bucket together
            s = re.sub(r"'[^']+'", "'X'", s)
            s = re.sub(r"`[^`]+`", "`X`", s)
            s = re.sub(r"\b\d+\b", "N", s)
            return s[:120]
    for line in clean.splitlines():
        s = line.strip()
        if s:
            return s[:120]
    return f"{stage}:no-output"


def classify_build_failure(rc: int, out: str):
    clean = strip_ansi(out)
    if rc < 0:
        sig = -rc
        try:
            name = signal.Signals(sig).name
        except ValueError:
            name = f"SIG{sig}"
        return "FAIL_COMPILER_CRASH", f"compiler-{name}"
    if "fMIR trusted kernel validation failed" in clean or "fmir-validate:" in clean:
        return "FAIL_VALIDATE", normalize_error("validate", clean)
    if "fMIR lowering failed" in clean:
        return "FAIL_LOWER", normalize_error("lower", clean)
    if "codegen" in clean.lower() or "ELF64" in clean or "Link" in clean:
        return "FAIL_CODEGEN", normalize_error("codegen", clean)
    if "parse error" in clean.lower() or "expected " in clean or "unexpected token" in clean.lower() or "error[E1" in clean:
        return "FAIL_PARSE", normalize_error("parse", clean)
    if "error[E2" in clean or "error[" in clean or "undefined" in clean or "cannot " in clean or "type mismatch" in clean:
        return "FAIL_TYPECHECK", normalize_error("typecheck", clean)
    return "FAIL_BUILD_OTHER", normalize_error("build", clean)


ERROR_RE = re.compile(r"// (?:GC_)?ERROR (.*)")


def expected_errors(path: Path):
    """Map line number -> list of patterns from the `// ERROR "pattern"` comments, as Go's own runner reads them."""
    want = {}
    for num, line in enumerate(path.read_text(encoding="utf-8", errors="replace").splitlines(), 1):
        if "////" in line:  # a commented-out test line
            continue
        m = ERROR_RE.search(line)
        if m:
            want[num] = [a or b for a, b in re.findall(r'"((?:[^"\\]|\\.)*)"|`([^`]*)`', m.group(1))]
    return want


def check_errors(test_path: Path, rel_name: str, zerogo: Path, timeout: float):
    """An errorcheck test passes when the checker reports an error on every ERROR line and on no other line.

    The message text is ZeroGo's own, so it does not decide the result; "matched" counts the lines whose
    text also matches Go's pattern."""
    t0 = time.monotonic()
    want = expected_errors(test_path)
    res = {"name": rel_name, "mode": "errorcheck", "want": len(want), "found": 0, "matched": 0, "extra": 0, "refused": False}

    def done(status, reason=""):
        res.update(status=status, reason=reason, ms=int((time.monotonic() - t0) * 1000))
        return res

    try:
        r = subprocess.run([str(zerogo), "lint", "--json", "--all-errors", str(test_path)], stdout=subprocess.PIPE,
                           stderr=subprocess.PIPE, text=True, errors="replace", timeout=timeout)
    except subprocess.TimeoutExpired:
        return done("FAIL_BUILD_TIMEOUT", f"lint-timeout>{timeout}s")
    if r.returncode < 0:
        return done("FAIL_COMPILER_CRASH", f"compiler-signal{-r.returncode}")
    try:
        report = json.loads(r.stdout)
    except ValueError:
        return done("FAIL_BUILD_OTHER", "lint wrote no JSON report")
    got = collections.defaultdict(list)
    for d in report.get("diagnostics", []):
        if d.get("severity") == "error":
            got[d.get("line", 0)].append(d.get("message", ""))
    res["refused"] = bool(got)
    res["found"] = len(want.keys() & got.keys())
    res["extra"] = len(got.keys() - want.keys())
    res["missing_lines"] = sorted(want.keys() - got.keys())
    res["extra_lines"] = sorted(got.keys() - want.keys())
    for line in want.keys() & got.keys():
        try:
            if all(any(re.search(p, m) for m in got[line]) for p in want[line]):
                res["matched"] += 1
        except re.error:
            pass
    if res["found"] < len(want) and res["extra"]:
        return done("FAIL_ERRORS", "missing and extra error lines")
    if res["found"] < len(want):
        return done("FAIL_ERRORS", "missing error lines" if got else "accepts a program that Go refuses")
    if res["extra"]:
        return done("FAIL_ERRORS", "extra error lines")
    return done("PASS")


def run_test(test_path: Path, rel_name: str, mode: str, run_args: list, zerogo: Path, build_timeout: float, run_timeout: float, compare_go: bool, build_args: list, info: dict):
    if mode == "errorcheck":
        return check_errors(test_path, rel_name, zerogo, build_timeout)
    t0 = time.monotonic()
    with tempfile.TemporaryDirectory(prefix="zg_conformance_") as tmp:
        bin_path = Path(tmp) / "testbin"
        # If trailing tokens after `// run` are sibling .go source files (e.g. `// run cmplxdivide1.go`),
        # pass them as build inputs rather than runtime argv.
        extra_srcs = []
        exec_args = []
        for a in run_args:
            cand = test_path.parent / a
            if a.endswith(".go") and cand.is_file():
                extra_srcs.append(str(cand))
            else:
                exec_args.append(a)
        build_target = str(test_path)
        if extra_srcs:
            pkg_dir = Path(tmp) / "pkg"
            pkg_dir.mkdir()
            shutil.copy2(test_path, pkg_dir / test_path.name)
            for es in extra_srcs:
                ep = Path(es)
                shutil.copy2(ep, pkg_dir / ep.name)
            build_target = str(pkg_dir)
        try:
            b = subprocess.run(
                [str(zerogo), "build", "--no-color", *build_args, "-o", str(bin_path), build_target],
                stdout=subprocess.PIPE,
                stderr=subprocess.PIPE,
                text=True,
                timeout=build_timeout,
            )
        except subprocess.TimeoutExpired:
            return {
                "name": rel_name,
                "mode": mode,
                "status": "FAIL_BUILD_TIMEOUT",
                "reason": f"build-timeout>{build_timeout}s",
                "ms": int((time.monotonic() - t0) * 1000),
            }

        combined = (b.stdout or "") + "\n" + (b.stderr or "")
        m = re.search(r"(\d+) of (\d+) allocations (?:use the heap|have no place)", b.stdout + b.stderr)
        if m:
            info.update(heap_sites=int(m[1]), alloc_sites=int(m[2]))
        if b.returncode != 0:
            st, reason = classify_build_failure(b.returncode, combined)
            return {
                "name": rel_name,
                "mode": mode,
                "status": st,
                "reason": reason,
                "ms": int((time.monotonic() - t0) * 1000),
            }

        if mode in ("compile", "build"):
            return {
                "name": rel_name,
                "mode": mode,
                "status": "PASS",
                "reason": "",
                "ms": int((time.monotonic() - t0) * 1000),
            }

        # Execute for `run` / `cmpout`
        try:
            r = subprocess.run(
                [str(bin_path)] + exec_args,
                stdout=subprocess.PIPE,
                stderr=subprocess.PIPE,
                text=True,
                timeout=run_timeout,
            )
        except subprocess.TimeoutExpired:
            return {
                "name": rel_name,
                "mode": mode,
                "status": "FAIL_RUN_TIMEOUT",
                "reason": f"run-timeout>{run_timeout}s",
                "ms": int((time.monotonic() - t0) * 1000),
            }

        if r.returncode != 0:
            if r.returncode < 0:
                sig = -r.returncode
                try:
                    sname = signal.Signals(sig).name
                except ValueError:
                    sname = f"SIG{sig}"
                return {
                    "name": rel_name,
                    "mode": mode,
                    "status": "FAIL_RUNTIME_CRASH",
                    "reason": f"runtime-{sname}",
                    "ms": int((time.monotonic() - t0) * 1000),
                }
            err_line = normalize_error("runtime", (r.stderr or "") + "\n" + (r.stdout or ""))
            return {
                "name": rel_name,
                "mode": mode,
                "status": "FAIL_RUNTIME_EXIT",
                "reason": f"exit={r.returncode}: {err_line}",
                "ms": int((time.monotonic() - t0) * 1000),
            }

        # Check expected output (.out file if present, or optional `go run` comparison)
        out_file = test_path.with_suffix(".out")
        if out_file.exists():
            expected = out_file.read_text(encoding="utf-8", errors="replace")
            # Go's own runner compares both streams together; println writes to stderr.
            if r.stdout != expected and r.stdout + r.stderr != expected:
                return {
                    "name": rel_name,
                    "mode": mode,
                    "status": "FAIL_OUTPUT_MISMATCH",
                    "reason": "stdout != .out",
                    "ms": int((time.monotonic() - t0) * 1000),
                }
        elif compare_go and (r.stdout or r.stderr):
            try:
                gr = subprocess.run(
                    ["go", "run", str(test_path)] + extra_srcs + exec_args,
                    stdout=subprocess.PIPE,
                    stderr=subprocess.PIPE,
                    text=True,
                    timeout=run_timeout * 2,
                )
                if gr.returncode == 0 and (r.stdout != gr.stdout or r.stderr != gr.stderr):
                    return {
                        "name": rel_name,
                        "mode": mode,
                        "status": "FAIL_OUTPUT_MISMATCH",
                        "reason": "output != go run",
                        "ms": int((time.monotonic() - t0) * 1000),
                    }
            except subprocess.TimeoutExpired:
                pass

        return {
            "name": rel_name,
            "mode": mode,
            "status": "PASS",
            "reason": "",
            "ms": int((time.monotonic() - t0) * 1000),
        }


def run_one(test_path: Path, rel_name: str, mode: str, run_args: list, zerogo: Path, build_timeout: float, run_timeout: float, compare_go: bool, build_args: list = ()):
    """The result of a test, with the allocations that need a heap when the compiler reports them."""
    info = {}
    res = run_test(test_path, rel_name, mode, run_args, zerogo, build_timeout, run_timeout, compare_go, build_args, info)
    return {**res, **info}


def main():
    ap = argparse.ArgumentParser(description="Run $GOROOT/test/ conformance harness against ZeroGo")
    ap.add_argument("--zerogo", default="bin/zerogo", help="Path to zerogo binary")
    ap.add_argument("--build-arg", action="append", default=[], help="Extra argument for `zerogo build`, for example --build-arg=--high-mir")
    ap.add_argument("--goroot", default="", help="Override GOROOT (default: `go env GOROOT`)")
    ap.add_argument("--subdir", default="", help="Subdirectory under $GOROOT/test (e.g. typeparam, fixedbugs)")
    ap.add_argument("--modes", default="run,compile,build", help="Comma-separated test directives to include (also: errorcheck)")
    ap.add_argument("--jobs", type=int, default=min(8, os.cpu_count() or 4), help="Parallel worker threads")
    ap.add_argument("--limit", type=int, default=0, help="Max tests to run (0 = all)")
    ap.add_argument("--filter", default="", help="Only run tests whose filename contains this substring")
    ap.add_argument("--build-timeout", type=float, default=15.0, help="Per-test build timeout (seconds)")
    ap.add_argument("--run-timeout", type=float, default=5.0, help="Per-test execution timeout (seconds)")
    ap.add_argument("--compare-go", action="store_true", help="Compare non-empty stdout against `go run`")
    ap.add_argument("--json", default="", help="Write full machine-readable report to JSON file")
    ap.add_argument("--verbose", action="store_true", help="Print every test result")
    args = ap.parse_args()

    goroot = args.goroot or subprocess.check_output(["go", "env", "GOROOT"], text=True).strip()
    test_dir = Path(goroot) / "test"
    if args.subdir:
        test_dir = test_dir / args.subdir
    if not test_dir.is_dir():
        print(f"error: test directory not found: {test_dir}", file=sys.stderr)
        sys.exit(2)

    zerogo = Path(args.zerogo).resolve()
    if not zerogo.is_file():
        print(f"error: zerogo binary not found: {zerogo}", file=sys.stderr)
        sys.exit(2)

    wanted_modes = {m.strip() for m in args.modes.split(",") if m.strip()}
    candidates = []
    skipped = collections.Counter()

    for p in sorted(test_dir.glob("*.go")):
        rel = str(p.relative_to(Path(goroot) / "test"))
        if args.filter and args.filter not in rel:
            continue
        mode, run_args, skip_reason = parse_directive(p)
        if skip_reason:
            skipped[skip_reason] += 1
            continue
        if mode not in wanted_modes:
            skipped[f"mode:{mode}"] += 1
            continue
        candidates.append((p, rel, mode, run_args))

    if args.limit > 0:
        candidates = candidates[:args.limit]

    t_start = time.monotonic()
    results = []
    with concurrent.futures.ThreadPoolExecutor(max_workers=args.jobs) as pool:
        futs = [
            pool.submit(run_one, p, rel, mode, run_args, zerogo, args.build_timeout, args.run_timeout, args.compare_go, args.build_arg)
            for (p, rel, mode, run_args) in candidates
        ]
        for fut in concurrent.futures.as_completed(futs):
            res = fut.result()
            results.append(res)
            if args.verbose:
                print(f"{res['status']:20s} {res['name']:36s} ({res['ms']}ms) {res['reason']}")

    results.sort(key=lambda r: r["name"])
    elapsed = time.monotonic() - t_start

    by_status = collections.Counter(r["status"] for r in results)
    by_reason = collections.Counter((r["status"], r["reason"]) for r in results if r["status"] != "PASS")
    reason_examples = collections.defaultdict(list)
    for r in results:
        if r["status"] != "PASS":
            key = (r["status"], r["reason"])
            if len(reason_examples[key]) < 3:
                reason_examples[key].append(r["name"])

    total = len(results)
    passed = by_status["PASS"]
    pct = (100.0 * passed / total) if total else 0.0

    print(f"\n=== ZeroGo $GOROOT/test/{args.subdir} Conformance Report ===")
    print(f"GOROOT : {goroot}")
    print(f"Tested : {total} (modes={','.join(sorted(wanted_modes))}, skipped={sum(skipped.values())})")
    print(f"Passed : {passed}/{total} ({pct:.1f}%) in {elapsed:.1f}s ({args.jobs} jobs)\n")

    ec = [r for r in results if r["mode"] == "errorcheck"]
    if ec:
        print(f"errorcheck: {sum(r['refused'] for r in ec)}/{len(ec)} programs refused; "
              f"{sum(r['found'] for r in ec)}/{sum(r['want'] for r in ec)} ERROR lines reported "
              f"({sum(r['matched'] for r in ec)} with a text that matches Go's); "
              f"{sum(r['extra'] for r in ec)} extra lines\n")

    print("By Stage:")
    for st, cnt in by_status.most_common():
        print(f"  {cnt:4d}  {st}")

    print("\nTop 25 Failure Reasons (Pareto):")
    for (st, reason), cnt in by_reason.most_common(25):
        ex = ", ".join(reason_examples[(st, reason)])
        print(f"  {cnt:4d}  [{st}] {reason}")
        print(f"        e.g.: {ex}")

    if args.json:
        report = {
            "goroot": goroot,
            "subdir": args.subdir,
            "modes": sorted(wanted_modes),
            "total": total,
            "passed": passed,
            "pass_rate_pct": round(pct, 2),
            "elapsed_s": round(elapsed, 2),
            "by_status": dict(by_status),
            "skipped": dict(skipped),
            "top_reasons": [
                {"status": st, "reason": reason, "count": cnt, "examples": reason_examples[(st, reason)]}
                for (st, reason), cnt in by_reason.most_common(40)
            ],
            "results": results,
        }
        Path(args.json).write_text(json.dumps(report, indent=2) + "\n", encoding="utf-8")
        print(f"\nWrote JSON report: {args.json}")


if __name__ == "__main__":
    main()
