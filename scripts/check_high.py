#!/usr/bin/env python3
"""Build testdata/s0/*.go through High-MIR for every target and compare with Go.

After a panic Go also writes the calls that led to it. So there the output must be the start
of that of Go, with the same status.

The linux-amd64 file runs on this processor. The compiler runs every file in a machine model
and refuses to write it when a line of the chain report fails.
"""

import subprocess
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
TARGETS = ("linux-amd64", "linux-riscv64")


def main() -> int:
    bad = 0
    for src in sorted((ROOT / "testdata" / "s0").glob("*.go")):
        with tempfile.TemporaryDirectory(prefix="zg_go_") as tmp:
            ref = Path(tmp) / "ref"
            subprocess.run(["go", "build", "-o", str(ref), str(src)], check=True)
            want = subprocess.run([str(ref)], capture_output=True, text=True)
        for target in TARGETS:
            with tempfile.TemporaryDirectory(prefix="zg_high_") as tmp:
                out = Path(tmp) / "program"
                b = subprocess.run([str(ROOT / "bin" / "zerogo"), "build", "--high-mir", "-v", f"--target={target}", "-o", str(out), str(src)], capture_output=True, text=True)
                lines = [l for l in b.stdout.splitlines() if l.startswith(target)]
                why = ""
                if b.returncode != 0:
                    why = "build: " + (b.stderr or b.stdout)
                elif len(lines) != 6 or any("| passed |" not in l for l in lines):
                    why = "report: " + b.stdout
                elif target == "linux-amd64":
                    got = subprocess.run([str(out)], capture_output=True, text=True, timeout=20)
                    err = want.stderr[: len(got.stderr)] if want.returncode == 2 and got.stderr.endswith("\n\n") else want.stderr
                    if (got.returncode, got.stdout, got.stderr) != (want.returncode, want.stdout, err):
                        why = f"output: {got.returncode} {got.stderr!r} instead of {want.returncode} {want.stderr!r}"
                print(f"{'FAIL' if why else 'PASS'} {src.name} {target}")
                if why:
                    print(why)
                    bad += 1
    return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main())
