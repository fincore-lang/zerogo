#!/usr/bin/env python3
"""Build testdata/s0/*.go through High-MIR for every target and compare with Go.

After a panic Go also writes the calls that led to it. So there the output must be the start
of that of Go, with the same status.

The linux-amd64 file runs on this processor. The compiler runs every file in a machine model
and refuses to write it when a line of the chain report fails.
"""

import os
import re
import subprocess
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
TARGETS = ("linux-amd64", "linux-riscv64")
# Programs with objects that have no bound. They must be refused without a heap.
# Programs that need a heap, with its size. The model of x64 in the chain has less than 1 MiB of heap.
HEAP = {"slices.go": "64M", "funcloops.go": "64M", "ifacemixed.go": "64K", "defers.go": "64K"}


# Arguments that must be refused, with a part of the message.
REFUSED = (
    (["--high-mir", "--heap=64M", "--strict"], "--heap works only with"),
    (["--high-mir", "--heap=64M", "--no-heap"], "--heap works only with"),
    (["--heap=64M"], "--heap works only with"),
    (["--high-mir", "--heap=1"], "--heap needs a size"),
    (["--high-mir", "--heap=4G"], "--heap needs a size"),
    (["--high-mir", "--heap=64M", "--target=rp2040"], ""),
    (["--high-mir", "--strict"], " heap: "),
    (["--high-mir", "--no-heap"], " heap: "),
)


def refusals() -> int:
    """A heap is there only when the user names its size, and never in strict mode."""
    bad = 0
    src = ROOT / "testdata" / "s0" / "slices.go"
    for args, text in REFUSED:
        with tempfile.TemporaryDirectory(prefix="zg_no_") as tmp:
            out = Path(tmp) / "program"
            b = subprocess.run([str(ROOT / "bin" / "zerogo"), "build", *args, "-o", str(out), str(src)], capture_output=True, text=True)
            ok = b.returncode != 0 and text in b.stderr and not out.exists()
            if "--heap=64M" not in args and ("--strict" in args or "--no-heap" in args):
                ok = ok and "--heap" not in b.stderr  # no offer
        print(f"{'PASS' if ok else 'FAIL'} refused: {' '.join(args)}")
        if not ok:
            print(b.returncode, b.stderr)
            bad += 1
    return bad


def library() -> int:
    """A package without main: every own function counts, and of an import only what they call."""
    bad = 0
    text = (ROOT / "testdata" / "lib" / "lib.go").read_text()
    for heap in ([], ["--heap=64M"]):
        for more, good in (("", True), ("\nfunc Own() map[int]int { return nil }\n", False)):
            with tempfile.TemporaryDirectory(prefix="zg_lib_") as tmp:
                src = Path(tmp) / "lib.go"
                src.write_text(text + more)
                cmd = [str(ROOT / "bin" / "zerogo"), "build", "--high-mir", *heap, "-o", str(Path(tmp) / "lib"), str(src)]
                b = subprocess.run(cmd, capture_output=True, text=True)
            ok = (b.returncode == 0) == good and (good or "Own() map[int]int" in b.stderr)
            print(f"{'PASS' if ok else 'FAIL'} package without main, {'good' if good else 'refused'} {' '.join(heap)}")
            if not ok:
                print(b.stderr)
                bad += 1
    return bad


# Programs whose own functions use package unsafe; sizes.go only asks for sizes.
UNSAFE_USERS = {"raw.go", "ifacelayout.go", "funclayout.go"}

UNSAFE = """package main

import "unsafe"

func size(p *uint32) byte { return *(*byte)(unsafe.Pointer(p)) }
func call(n uint32) byte  { return size(&n) }
func free(n int) int      { return n + 1 }
func main()               { println(call(7), free(1)) }
"""


def unsafe_names() -> int:
    with tempfile.TemporaryDirectory(prefix="zg_unsafe_") as tmp:
        src = Path(tmp) / "u.go"
        src.write_text(UNSAFE)
        b = subprocess.run([str(ROOT / "bin" / "zerogo"), "build", "--high-mir", "-v", "-o", str(Path(tmp) / "u"), str(src)], capture_output=True, text=True)
    got = [l for l in b.stdout.splitlines() if l.startswith("unsafe: ")]
    calls = "calls a function with package unsafe"
    ok = sorted(got) == [f"unsafe: main.call {calls}", f"unsafe: main.main {calls}", "unsafe: main.size uses package unsafe"]
    print(f"{'PASS' if ok else 'FAIL'} names of functions with package unsafe")
    if not ok:
        print(b.stdout, b.stderr)
    return 0 if ok else 1


IFACE_PRINT = """package main

type T struct{ a, b int }

func main() {
	var x any = T{1, 2}
	var e error
	var p any = &T{}
	println(x, e, p)
}
"""


def iface_print() -> int:
    """An interface prints as two words in hexadecimal, as Go does; Go does not promise the addresses."""
    form = re.compile(r"^\(0x[0-9a-f]+,0x[0-9a-f]+\) \(0x0,0x0\) \(0x[0-9a-f]+,0x[0-9a-f]+\)\n$")
    with tempfile.TemporaryDirectory(prefix="zg_print_") as tmp:
        src, out = Path(tmp) / "p.go", Path(tmp) / "p"
        src.write_text(IFACE_PRINT)
        b = subprocess.run([str(ROOT / "bin" / "zerogo"), "build", "--high-mir", "-o", str(out), str(src)], capture_output=True, text=True)
        got = subprocess.run([str(out)], capture_output=True, text=True) if b.returncode == 0 else None
        ref = Path(tmp) / "ref"
        subprocess.run(["go", "build", "-o", str(ref), str(src)], check=True)
        want = subprocess.run([str(ref)], capture_output=True, text=True)
    ok = got is not None and bool(form.match(got.stderr)) and bool(form.match(want.stderr))
    print(f"{'PASS' if ok else 'FAIL'} the form of an interface in println")
    if not ok:
        print(b.stderr if got is None else got.stderr)
    return 0 if ok else 1


def hmir_tool() -> int:
    """A program in the text of High-MIR is a whole tool: arguments, a file in, a file out, a status."""
    bad = 0
    src = ROOT / "testdata" / "hmir" / "upper.hmir"
    for target in TARGETS:
        with tempfile.TemporaryDirectory(prefix="zg_hmir_") as tmp:
            out = Path(tmp) / "upper"
            b = subprocess.run([str(ROOT / "bin" / "zerogo"), "build", "--high-mir", "-v", f"--target={target}", "-o", str(out), str(src)], capture_output=True, text=True)
            lines = [l for l in b.stdout.splitlines() if l.startswith(target)]
            ok = b.returncode == 0 and len(lines) == 6 and all("| passed |" in l for l in lines)
            if ok and target == "linux-amd64":
                (Path(tmp) / "in.txt").write_text("hello, World!\nabc xyz 123\n")
                r = subprocess.run([str(out), str(Path(tmp) / "in.txt"), str(Path(tmp) / "out.txt")], capture_output=True)
                missing = subprocess.run([str(out), str(Path(tmp) / "none.txt"), str(Path(tmp) / "x.txt")], capture_output=True)
                none = subprocess.run([str(out)], capture_output=True)
                ok = r.returncode == 0 and (Path(tmp) / "out.txt").read_text() == "HELLO, WORLD!\nABC XYZ 123\n" and missing.returncode == 3 and none.returncode == 2
        print(f"{'PASS' if ok else 'FAIL'} upper.hmir {target}")
        if not ok:
            print(b.stdout + b.stderr)
            bad += 1
    return bad


def hmir_programs() -> int:
    """Every program of testdata/hmir with a main passes the whole chain for both targets."""
    bad = 0
    for src in sorted((ROOT / "testdata" / "hmir").glob("*.hmir")):
        if "func @main(" not in src.read_text():
            continue
        for target in TARGETS:
            with tempfile.TemporaryDirectory(prefix="zg_hmirprog_") as tmp:
                b = subprocess.run([str(ROOT / "bin" / "zerogo"), "build", "--high-mir", "-v", f"--target={target}", "-o", str(Path(tmp) / "p"), str(src)], capture_output=True, text=True)
            lines = [l for l in b.stdout.splitlines() if l.startswith(target)]
            ok = b.returncode == 0 and len(lines) == 6 and all("| passed |" in l for l in lines)
            print(f"{'PASS' if ok else 'FAIL'} {src.name} {target}")
            if not ok:
                print(b.stdout + b.stderr)
                bad += 1
    return bad


def hmir_tests() -> int:
    """zerogo test runs the functions @test.*() -> u8 of a text of High-MIR, and fails when one fails."""
    src = ROOT / "testdata" / "hmir" / "bits.hmir"
    with tempfile.TemporaryDirectory(prefix="zg_hmirtest_") as tmp:
        good = Path(tmp) / "bits.hmir"
        good.write_text(src.read_text())
        bad = Path(tmp) / "bad.hmir"
        bad.write_text(src.read_text().replace("%0: u32 = const 10", "%0: u32 = const 11"))
        z = str(ROOT / "bin" / "zerogo")
        a = subprocess.run([z, "test", str(good)], capture_output=True, text=True)
        b = subprocess.run([z, "test", str(bad)], capture_output=True, text=True)
        rv = subprocess.run([z, "test", "--target=linux-riscv64", str(good)], capture_output=True, text=True)
    want = "--- PASS: test.bits.Zero\n--- PASS: test.bits.AllOnes\n--- PASS: test.bits.Some\n"
    ok = a.returncode == 0 and a.stdout == want and b.returncode == 1 and "--- FAIL: test.bits.Some" in b.stdout and rv.returncode == 0
    print(f"{'PASS' if ok else 'FAIL'} zerogo test bits.hmir")
    if not ok:
        print(a.stdout + a.stderr + b.stdout + b.stderr + rv.stderr)
    return 0 if ok else 1


def hmir_text() -> int:
    src = ROOT / "testdata" / "hmir" / "text.hmir"
    names = [f"Len{n}" for n in (0, 1, 7, 8, 9, 15, 16, 17, 64, 300)] + ["Terminator"]
    want = "".join(f"--- PASS: test.text.{name}\n" for name in names)
    with tempfile.TemporaryDirectory(prefix="zg_text_") as tmp:
        a = subprocess.run([str(ROOT / "bin" / "zerogo"), "test", "-o", str(Path(tmp) / "x64.test"), str(src)], capture_output=True, text=True)
    ok = a.returncode == 0 and a.stdout == want
    print(f"{'PASS' if ok else 'FAIL'} zerogo test text.hmir")
    if not ok:
        print(a.stdout + a.stderr)
    return 0 if ok else 1


def hmir_files() -> int:
    """The file primitives: zerogo test runs files.hmir in an empty directory on linux-amd64 and
    builds it for linux-riscv64, where the model of the chain runs it."""
    src = ROOT / "testdata" / "hmir" / "files.hmir"
    z = str(ROOT / "bin" / "zerogo")
    want = "".join(f"--- PASS: test.files.{n}\n" for n in ("Append", "ReadAt", "Sync", "Lock", "Rename"))
    with tempfile.TemporaryDirectory(prefix="zg_files_") as tmp:
        a = subprocess.run([z, "test", "-o", str(Path(tmp) / "x64.test"), str(src)], capture_output=True, text=True, cwd=tmp)
        rv = subprocess.run([z, "test", "--target=linux-riscv64", "-o", str(Path(tmp) / "rv.test"), str(src)], capture_output=True, text=True, cwd=tmp)
    ok = a.returncode == 0 and a.stdout == want and rv.returncode == 0
    print(f"{'PASS' if ok else 'FAIL'} zerogo test files.hmir")
    if not ok:
        print(a.stdout + a.stderr + rv.stderr)
    return 0 if ok else 1


def hmir_fmt() -> int:
    """zerogo fmt writes the readable text; it is a fixed point, and it is the same graph as the file."""
    bad = 0
    z = str(ROOT / "bin" / "zerogo")
    for src in sorted((ROOT / "testdata" / "hmir").glob("*.hmir")):
        with tempfile.TemporaryDirectory(prefix="zg_fmt_") as tmp:
            a = subprocess.run([z, "fmt", str(src)], capture_output=True, text=True)
            again = Path(tmp) / "again.hmir"
            again.write_text(a.stdout)
            b = subprocess.run([z, "fmt", str(again)], capture_output=True, text=True)
            fa = subprocess.run([z, "fmt", "--flat", str(src)], capture_output=True, text=True)
            fb = subprocess.run([z, "fmt", "--flat", str(again)], capture_output=True, text=True)
        ok = a.returncode == 0 and b.returncode == 0 and a.stdout == b.stdout and fa.returncode == 0 and fa.stdout == fb.stdout
        print(f"{'PASS' if ok else 'FAIL'} zerogo fmt {src.name}")
        if not ok:
            print(a.stderr + b.stderr + fa.stderr + fb.stderr)
            bad += 1
    return bad


def main() -> int:
    bad = refusals() + library() + unsafe_names() + iface_print() + hmir_tool() + hmir_tests() + hmir_text() + hmir_programs() + hmir_fmt() + hmir_files()
    for src in sorted((ROOT / "testdata" / "s0").glob("*.go")):
        with tempfile.TemporaryDirectory(prefix="zg_go_") as tmp:
            ref = Path(tmp) / "ref"
            subprocess.run(["go", "build", "-o", str(ref), str(src)], check=True)
            want = subprocess.run([str(ref)], capture_output=True, text=True, errors="replace")
        for target in TARGETS:
            with tempfile.TemporaryDirectory(prefix="zg_high_") as tmp:
                out = Path(tmp) / "program"
                cmd = [str(ROOT / "bin" / "zerogo"), "build", "--high-mir", "-v", f"--target={target}", "-o", str(out), str(src)]
                why = ""
                if src.name in HEAP:
                    b = subprocess.run(cmd, capture_output=True, text=True)
                    if b.returncode == 0 or " heap: " not in b.stderr or out.exists():
                        why = "a program without bounds must be refused when no heap is allowed"
                    cmd.insert(3, "--heap=" + HEAP[src.name])
                # ZEROGO_HMIR: the readable text and the flat text of the program parse to the same graph.
                b = subprocess.run(cmd, capture_output=True, text=True, env={**os.environ, "ZEROGO_HMIR": str(Path(tmp) / "p.hmir")})
                lines = [l for l in b.stdout.splitlines() if l.startswith(target)]
                if why:
                    pass
                elif b.returncode != 0:
                    why = "build: " + (b.stderr or b.stdout)
                elif len(lines) != 6 or any("| passed |" not in l for l in lines):
                    why = "report: " + b.stdout
                # The report names the functions of the program that use package unsafe; a package of std may
                # use it too (strconv for the bits of a float).
                elif (src.name in UNSAFE_USERS) != bool(re.search(r"^unsafe: main\.\S+ uses package unsafe", b.stdout, re.M)):
                    why = "the functions with package unsafe are not named"
                elif target == "linux-amd64":
                    got = subprocess.run([str(out)], capture_output=True, text=True, errors="replace", timeout=20)
                    # The address of the fault is not the same in two builds.
                    text = re.sub(r"(SIGSEGV: segmentation violation) .*\]", r"\1]", want.stderr)
                    err = text[: len(got.stderr)] if want.returncode == 2 and got.stderr.endswith("\n\n") else text
                    if (got.returncode, got.stdout, got.stderr) != (want.returncode, want.stdout, err):
                        why = f"output: {got.returncode} {got.stderr!r} instead of {want.returncode} {want.stderr!r}"
                print(f"{'FAIL' if why else 'PASS'} {src.name} {target}")
                if why:
                    print(why)
                    bad += 1
    return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main())
