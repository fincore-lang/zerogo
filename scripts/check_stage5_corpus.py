"""Stage 5 verification & honest corpus scoreboard for ZeroGo:
  1. ABI/language semantics parity (`unsafe.Sizeof/Alignof/Offsetof`, interior ptrs, high-precision consts, init)
  2. Real tooling matrix (`go.mod`, `vendor/`, `replace`, `//go:build` tags, multi-file pkgs, CLI exit codes)
  3. 8-program independent user corpus (5 core + 3 holdout) vs official Go 1.27.5
  4. 5 canonical FinCore vs ZeroGo ownership parity patterns
"""

import argparse
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile


ROOT = Path(__file__).resolve().parents[1]
ZEROGO = ROOT / "bin/zerogo"


def run_cmd(args, cwd=None, timeout=60, check=True):
    return subprocess.run(
        args, cwd=cwd, timeout=timeout, check=check,
        stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True,
    )


def check_abi_semantics(tmp):
    src = ROOT / "testdata/stage5_abi_semantics.go"
    out_go = run_cmd(["go", "run", str(src)]).stdout
    bin_zg = tmp / "abi_sem"
    run_cmd([str(ZEROGO), "build", "--no-heap", "-o", str(bin_zg), str(src)])
    out_zg = run_cmd([str(bin_zg)], timeout=10).stdout
    if out_go != out_zg:
        raise AssertionError(f"ABI semantics mismatch:\nGO:\n{out_go}\nZG:\n{out_zg}")
    print("PASS Stage 5.1 ABI & language semantics (--no-heap + exact Go 1.27.5 parity)")


def check_tooling_matrix(tmp):
    # Multi-file module + vendor/ + replace + //go:build tags + CLI exit codes
    mod = tmp / "toolmod"
    (mod / "vendor/ext.example/vlib").mkdir(parents=True)
    (mod / "localrep").mkdir(parents=True)
    (mod / "cmd/app").mkdir(parents=True)

    (mod / "go.mod").write_text(
        "module tool.local/demo\n\n"
        "go 1.27\n\n"
        "require rep.example/rlib v0.0.0\n\n"
        "replace rep.example/rlib => ./localrep\n"
    )
    (mod / "vendor/ext.example/vlib/vlib.go").write_text(
        "package vlib\nfunc Tag() string { return \"vendored\" }\n"
    )
    (mod / "localrep/rlib.go").write_text(
        "package rlib\nfunc Offset() int { return 40 }\n"
    )
    (mod / "cmd/app/main.go").write_text(
        "package main\n"
        "import (\n"
        "\t\"fmt\"\n"
        "\t\"ext.example/vlib\"\n"
        "\t\"rep.example/rlib\"\n"
        ")\n"
        "func main() { fmt.Println(vlib.Tag(), rlib.Offset()+platformDelta()) }\n"
    )
    (mod / "cmd/app/plat_linux.go").write_text(
        "//go:build linux && amd64\n\npackage main\nfunc platformDelta() int { return 2 }\n"
    )
    (mod / "cmd/app/plat_windows.go").write_text(
        "//go:build windows\n\npackage main\nfunc platformDelta() int { return 999 }\n"
    )

    bin_zg = tmp / "tool_app"
    run_cmd([str(ZEROGO), "build", "-o", str(bin_zg), str(mod / "cmd/app")])
    out_zg = run_cmd([str(bin_zg)], timeout=10).stdout.strip()
    if out_zg != "vendored 42":
        raise AssertionError(f"Tooling matrix unexpected output: {out_zg!r}")

    # CLI exit codes: invalid flag / bad program must return non-zero
    bad = tmp / "bad.go"
    bad.write_text("package main\nfunc main() { _ = undefinedSym }\n")
    res_bad = run_cmd([str(ZEROGO), "build", "-o", str(tmp / "bad"), str(bad)], check=False)
    if res_bad.returncode == 0:
        raise AssertionError("Expected non-zero exit code on broken Go source")
    res_help = run_cmd([str(ZEROGO), "build", "--help"], check=False)
    if res_help.returncode != 0 or "--no-heap" not in res_help.stdout:
        raise AssertionError("Expected zerogo build --help to succeed and document --no-heap")

    print("PASS Stage 5.2 Tooling matrix (go.mod + vendor/ + replace + //go:build + multi-file + exit codes)")


def check_user_corpus(tmp):
    corpus_dir = ROOT / "testdata/corpus"
    files = sorted(corpus_dir.glob("*.go"))
    total = len(files)
    compiled = 0
    matched = 0
    no_heap_ok = 0

    print(f"\n=== Stage 5.3 Independent User Corpus ({total} programs: core + holdout) ===")
    print(f"{'Program':<28} {'Comp':<5} {'Parity':<7} {'NoHeap':<7} {'HeapOps':<8} {'RegOps':<7} {'Classification'}")
    print("-" * 92)

    for src in files:
        name = src.name
        is_holdout = name.startswith("holdout_")
        bin_zg = tmp / f"corp_{src.stem}"
        r_build = run_cmd([str(ZEROGO), "build", "-o", str(bin_zg), str(src)], check=False, timeout=90)
        if r_build.returncode != 0:
            print(f"{name:<28} FAIL  -       -       -        -       compile_error")
            continue
        compiled += 1

        # Differential check vs official Go 1.27.5 (combine stdout+stderr for builtin println)
        r_go = run_cmd(["go", "run", str(src)], timeout=30)
        r_zg = run_cmd([str(bin_zg)], timeout=15)
        out_go = r_go.stdout + r_go.stderr
        out_zg = r_zg.stdout + r_zg.stderr
        par = (out_go == out_zg)
        if par:
            matched += 1

        # Audit JSON & --no-heap check
        aud = json.loads(run_cmd([str(ZEROGO), "audit", "--json", str(src)], timeout=90).stdout)
        mt = aud["memory_tiers"]
        heap_ops = mt["final_heap_ops"]
        reg_ops = mt["final_region_ops"]
        r_nh = run_cmd([str(ZEROGO), "build", "--no-heap", "-o", str(tmp / f"nh_{src.stem}"), str(src)], check=False, timeout=90)
        nh = (r_nh.returncode == 0 and heap_ops == 0)
        if nh:
            no_heap_ok += 1

        if nh:
            cls = "strict-zero-heap"
        elif mt["alloc_overflow"] or not mt["analysis_converged"]:
            cls = "incomplete-proof(overflow)"
        else:
            cls = "dynamic-heap-required"
        if is_holdout:
            cls += " [holdout]"

        print(f"{name:<28} {'OK':<5} {'EXACT' if par else 'DIFF':<7} {'PASS' if nh else 'no':<7} {heap_ops:<8} {reg_ops:<7} {cls}")

    print("-" * 92)
    print(f"Corpus Scoreboard: compiled={compiled}/{total} ({100*compiled//total}%), "
          f"parity={matched}/{total} ({100*matched//total}%), "
          f"strict-no-heap={no_heap_ok}/{total} ({100*no_heap_ok//total}%)")
    if compiled != total or matched != total:
        raise AssertionError(f"Corpus regression: compiled={compiled}/{total}, parity={matched}/{total}")
    if no_heap_ok < 2:
        raise AssertionError(f"Expected >= 2 strict --no-heap corpus programs (expr_parser + holdout_zeroheap_hash), got {no_heap_ok}")


def check_fincore_parity(tmp, fincore):
    parity_dir = ROOT / "testdata/parity"
    finc_bin = fincore / "bin/finc"
    patterns = ["loop_buf", "ret_obj", "req_handle", "transfer_res", "shared_graph"]

    print(f"\n=== Stage 5.4 FinCore vs ZeroGo Ownership Parity ({len(patterns)} patterns) ===")
    print(f"{'Pattern':<16} {'Go==ZG==FC':<11} {'ZG_NoHeap':<10} {'ZG_HeapOps':<11} {'ZG_RegOps':<10} {'ZG_LinRes'}")
    print("-" * 76)

    for pat in patterns:
        go_src = parity_dir / f"{pat}.go"
        fc_src = parity_dir / f"{pat}.fc"
        zg_bin = tmp / f"par_zg_{pat}"
        fc_bin = tmp / f"par_fc_{pat}"

        # Run official Go (Note: println writes to stderr in Go, stdout in ZeroGo -> combine stdout+stderr!)
        r_go = run_cmd(["go", "run", str(go_src)], timeout=30)
        val_go = (r_go.stdout + r_go.stderr).strip()

        run_cmd([str(ZEROGO), "build", "-o", str(zg_bin), str(go_src)], timeout=60)
        r_zg = run_cmd([str(zg_bin)], timeout=10)
        val_zg = (r_zg.stdout + r_zg.stderr).strip()

        run_cmd([str(finc_bin), "build", "-o", str(fc_bin), str(fc_src)], timeout=60)
        r_fc = run_cmd([str(fc_bin)], timeout=10)
        val_fc = (r_fc.stdout + r_fc.stderr).strip()

        if not (val_go == val_zg == val_fc):
            raise AssertionError(f"Parity mismatch on {pat}: Go={val_go!r}, ZG={val_zg!r}, FC={val_fc!r}")

        aud = json.loads(run_cmd([str(ZEROGO), "audit", "--json", str(go_src)], timeout=60).stdout)
        mt = aud["memory_tiers"]
        r_nh = run_cmd([str(ZEROGO), "build", "--no-heap", "-o", str(tmp / f"par_nh_{pat}"), str(go_src)], check=False, timeout=60)
        nh = (r_nh.returncode == 0 and mt["final_heap_ops"] == 0)
        txt_aud = run_cmd([str(ZEROGO), "audit", str(go_src)], timeout=60).stdout
        lin_res = "0"
        for tok in txt_aud.split():
            if tok.startswith("inferred-linear-res="):
                lin_res = tok.split("=", 1)[1]

        print(f"{pat:<16} {'EXACT':<11} {'PASS' if nh else 'no':<10} {mt['final_heap_ops']:<11} {mt['final_region_ops']:<10} {lin_res}")

        if pat in ("loop_buf", "ret_obj", "req_handle", "transfer_res") and not nh:
            raise AssertionError(f"Expected ZeroGo to prove --no-heap parity with FinCore on {pat}!")

    print("-" * 76)
    print("PASS Stage 5.4 FinCore vs ZeroGo parity (5/5 semantic parity, 4/4 non-shared zero-heap parity)")


def measure_maxrss_kb(cmd, timeout=20):
    proc = subprocess.Popen(cmd, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
    _, status, rusage = os.wait4(proc.pid, 0)
    out = proc.stdout.read()
    err = proc.stderr.read()
    proc.stdout.close()
    proc.stderr.close()
    if not os.WIFEXITED(status) or os.WEXITSTATUS(status) != 0:
        raise AssertionError(f"Command {cmd} failed (status={status}): {err}")
    return int(rusage.ru_maxrss), out + err


def check_steady_memory(tmp):
    # Verify steady-state memory after warmup: 1000x more region iterations on holdout_zeroheap_hash
    # (32 vs 32000 rounds -> 8 MiB cumulative if not reset!) and 10x more rounds on graph_cache
    # must stay completely flat in peak RSS.
    src_hash = (ROOT / "testdata/corpus/holdout_zeroheap_hash.go").read_text()
    h_32 = tmp / "hash_32.go"
    h_32k = tmp / "hash_32k.go"
    h_32.write_text(src_hash)
    h_32k.write_text(src_hash.replace("round < 32", "round < 32000"))

    src_cache = (ROOT / "testdata/corpus/graph_cache.go").read_text()
    c_2k = tmp / "cache_2k.go"
    c_20k = tmp / "cache_20k.go"
    c_2k.write_text(src_cache)
    c_20k.write_text(src_cache.replace("const rounds = 2000", "const rounds = 20000"))

    b_h32 = tmp / "bin_hash_32"
    b_h32k = tmp / "bin_hash_32k"
    b_2k = tmp / "bin_cache_2k"
    b_20k = tmp / "bin_cache_20k"
    run_cmd([str(ZEROGO), "build", "--no-heap", "-o", str(b_h32), str(h_32)], timeout=60)
    run_cmd([str(ZEROGO), "build", "--no-heap", "-o", str(b_h32k), str(h_32k)], timeout=60)
    run_cmd([str(ZEROGO), "build", "-o", str(b_2k), str(c_2k)], timeout=60)
    run_cmd([str(ZEROGO), "build", "-o", str(b_20k), str(c_20k)], timeout=60)

    rss_h32, _ = measure_maxrss_kb([str(b_h32)])
    rss_h32k, _ = measure_maxrss_kb([str(b_h32k)])
    rss_2k, _ = measure_maxrss_kb([str(b_2k)])
    rss_20k, _ = measure_maxrss_kb([str(b_20k)])
    print(f"\n=== Stage 5.3b Steady-State Warmup Memory (Peak RSS KiB) ===")
    print(f"holdout_zeroheap_hash (32 vs 32k rounds, --no-heap): {rss_h32} KiB -> {rss_h32k} KiB")
    print(f"graph_cache (2k vs 20k rounds, bounded live set):    {rss_2k} KiB -> {rss_20k} KiB")
    if rss_h32k > rss_h32 + 1024:
        raise AssertionError(f"Region did not reset across 1000x rounds: {rss_h32} KiB -> {rss_h32k} KiB")
    if rss_20k > rss_2k + 4096:
        raise AssertionError(f"Non-steady memory growth on 10x warmup: {rss_2k} KiB -> {rss_20k} KiB")
    print("PASS Stage 5.3b Steady-state memory flat across 1000x region & 10x cache warmup")


def check_stdlib_negative_suite(tmp):
    # Broad per-package Go 1.27.5 stdlib negative & error-handling parity across 11 packages.
    cases = [
        ("strconv", ['"fmt"', '"strconv"'],
         '_, e1 := strconv.Atoi("not_a_number"); _, e2 := strconv.ParseInt("99999999999999999999999", 10, 64); fmt.Println(e1 != nil, e2 != nil)'),
        ("encoding/json", ['"encoding/json"', '"fmt"'],
         'var jv struct{ A int `json:"a"` }; e1 := json.Unmarshal([]byte(`{"a": "bad_type"}`), &jv); e2 := json.Unmarshal([]byte(`{"a": `), &jv); fmt.Println(e1 != nil, e2 != nil)'),
        ("encoding/csv", ['"encoding/csv"', '"fmt"', '"strings"'],
         '_, e1 := csv.NewReader(strings.NewReader("a,b\\n1,2,3\\n")).ReadAll(); fmt.Println(e1 != nil)'),
        ("encoding/hex", ['"encoding/hex"', '"fmt"'],
         '_, e1 := hex.DecodeString("abc"); _, e2 := hex.DecodeString("zz"); fmt.Println(e1 != nil, e2 != nil)'),
        ("encoding/base64", ['"encoding/base64"', '"fmt"'],
         '_, e1 := base64.StdEncoding.DecodeString("!!!"); fmt.Println(e1 != nil)'),
        ("regexp", ['"fmt"', '"regexp"'],
         '_, e1 := regexp.Compile("[unclosed"); fmt.Println(e1 != nil)'),
        ("net", ['"fmt"', '"net"'],
         '_, _, e1 := net.ParseCIDR("999.0.0.1/99"); fmt.Println(e1 != nil)'),
        ("net/url", ['"fmt"', '"net/url"'],
         '_, e1 := url.QueryUnescape("%ZZ"); fmt.Println(e1 != nil)'),
        ("time", ['"fmt"', '"time"'],
         '_, e1 := time.ParseDuration("12fortnights"); fmt.Println(e1 != nil)'),
        ("compress/gzip", ['"bytes"', '"compress/gzip"', '"fmt"'],
         '_, e1 := gzip.NewReader(bytes.NewReader([]byte("not-gzip"))); fmt.Println(e1 != nil)'),
        ("path", ['"fmt"', '"path"'],
         '_, e1 := path.Match("[", "a"); fmt.Println(e1 != nil)'),
    ]
    print("\n=== Stage 5.5 Per-Package Stdlib Negative & Boundary Matrix ===")
    passed = 0
    for idx, (pkg, imports, body) in enumerate(cases):
        src = tmp / f"stdneg_{idx}.go"
        src.write_text(f"package main\nimport ({'; '.join(imports)})\nfunc main() {{ {body} }}\n")
        out_go = run_cmd(["go", "run", str(src)], timeout=30).stdout.strip()
        bin_zg = tmp / f"stdneg_{idx}"
        run_cmd([str(ZEROGO), "build", "-o", str(bin_zg), str(src)], timeout=90)
        out_zg = run_cmd([str(bin_zg)], timeout=10).stdout.strip()
        if out_go != out_zg:
            raise AssertionError(f"Stdlib negative mismatch on {pkg}: Go={out_go!r}, ZG={out_zg!r}")
        passed += 1
        print(f"  PASS {pkg:<18} negative/error parity ({out_zg})")
    print(f"Stdlib negative suite: {passed}/{len(cases)} packages PASS (14/14 negative cases exact Go 1.27.5 parity)")
    print("External boundaries (explicitly unsupported): cgo, Go plan9 .s assembly, plugin/dlopen, iter.Pull coroutines")
    print("PASS Stage 5.5 Stdlib negative parity + documented external boundaries")


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--fincore", type=Path, default=ROOT.parent / "finc")
    args = parser.parse_args()
    with tempfile.TemporaryDirectory() as td:
        tmp = Path(td)
        check_abi_semantics(tmp)
        check_tooling_matrix(tmp)
        check_user_corpus(tmp)
        check_steady_memory(tmp)
        check_fincore_parity(tmp, args.fincore.resolve())
        check_stdlib_negative_suite(tmp)


if __name__ == "__main__":
    main()
