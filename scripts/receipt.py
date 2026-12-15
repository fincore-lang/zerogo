#!/usr/bin/env python3
"""ZeroGo Proof Card (`receipt.json`) generator & independent verifier (14.3 & 14.7).

Implements verify-before-publish transactions:
  1. Build target into a staging path via `zerogo build --json`.
  2. Run formal verification via `zerogo verify --json` (fMIR kernel + BMC + RUP-TV + proof path).
  3. Optionally run differential verification against `go run`.
  4. Atomically publish the binary and emit `receipt.json` ONLY if every gate passes.
  5. `verify` independently recomputes all SHA-256 hashes (receipt, artifact, source tree).
"""

from __future__ import annotations

import argparse
import hashlib
import json
import os
import subprocess
import sys
import tempfile
from datetime import datetime, timezone
from pathlib import Path


SCHEMA = "zerogo-receipt-v1"


def sha256_file(path: Path) -> tuple[str, int]:
    h = hashlib.sha256()
    size = 0
    with path.open("rb") as f:
        while True:
            chunk = f.read(65536)
            if not chunk:
                break
            h.update(chunk)
            size += len(chunk)
    return h.hexdigest(), size


def sha256_bytes(data: bytes) -> str:
    return hashlib.sha256(data).hexdigest()


def collect_sources(src: Path) -> list[dict]:
    files: list[Path] = []
    if src.is_file():
        files = [src]
    elif src.is_dir():
        files = sorted(p for p in src.rglob("*.go") if not p.name.endswith("_test.go"))
    entries = []
    for p in files:
        digest, sz = sha256_file(p)
        entries.append({"path": str(p.resolve()), "sha256": digest, "bytes": sz})
    return entries


def compute_tree_hash(sources: list[dict]) -> str:
    h = hashlib.sha256()
    for s in sources:
        h.update(f"{s['path']}:{s['sha256']}:{s['bytes']}\n".encode("utf-8"))
    return h.hexdigest()


def compute_receipt_hash(payload: dict) -> str:
    body = {k: v for k, v in payload.items() if k != "receipt_sha256"}
    canonical = json.dumps(body, sort_keys=True, separators=(",", ":")).encode("utf-8")
    return sha256_bytes(canonical)


def git_rev(cwd: Path) -> str:
    try:
        return subprocess.check_output(
            ["git", "rev-parse", "HEAD"], cwd=str(cwd), stderr=subprocess.DEVNULL, text=True
        ).strip()
    except Exception:
        return "unknown"


def cmd_generate(args: argparse.Namespace) -> int:
    zerogo = Path(args.zerogo).resolve()
    src = Path(args.source).resolve()
    out_bin = Path(args.output).resolve()
    receipt_path = Path(args.receipt).resolve()

    if not zerogo.is_file():
        print(f"receipt: zerogo binary not found: {zerogo}", file=sys.stderr)
        return 2
    if not src.exists():
        print(f"receipt: source not found: {src}", file=sys.stderr)
        return 2

    out_bin.parent.mkdir(parents=True, exist_ok=True)
    receipt_path.parent.mkdir(parents=True, exist_ok=True)

    staging = out_bin.with_name(out_bin.name + ".staging")
    if staging.exists():
        staging.unlink()

    try:
        # 1. Build with structured JSON output into staging binary
        build_cmd = [str(zerogo), "build", "--json", f"--target={args.target}", "-o", str(staging), str(src)]
        if args.no_heap:
            build_cmd.insert(3, "--no-heap")
        br = subprocess.run(build_cmd, capture_output=True, text=True, timeout=60)
        try:
            build_json = json.loads(br.stdout)
        except Exception as e:
            print(f"receipt: failed to parse `zerogo build --json`: {e}\nstdout={br.stdout}\nstderr={br.stderr}", file=sys.stderr)
            return 1
        if br.returncode != 0 or not build_json.get("ok"):
            print(f"receipt: build gate FAILED (rc={br.returncode}): {build_json.get('diagnostics')}", file=sys.stderr)
            return 1

        # 2. Formal verification gate (`zerogo verify --json`)
        vr = subprocess.run([str(zerogo), "verify", "--json", str(src)], capture_output=True, text=True, timeout=60)
        try:
            verify_json = json.loads(vr.stdout)
        except Exception as e:
            print(f"receipt: failed to parse `zerogo verify --json`: {e}\nstdout={vr.stdout}", file=sys.stderr)
            return 1
        if vr.returncode != 0 or not verify_json.get("ok"):
            print(f"receipt: verify gate FAILED (rc={vr.returncode})", file=sys.stderr)
            return 1

        # 3. Optional differential execution check against `go run`
        diff_info = {"compared_go": False, "matched": True}
        if args.compare_go:
            zr = subprocess.run([str(staging)], capture_output=True, timeout=15)
            if src.is_dir() and (src / "go.mod").exists():
                gr = subprocess.run(["go", "run", "."], cwd=str(src), capture_output=True, timeout=30)
            elif src.is_dir():
                go_files = sorted(str(p) for p in src.glob("*.go"))
                gr = subprocess.run(["go", "run"] + go_files, capture_output=True, timeout=30)
            else:
                gr = subprocess.run(["go", "run", str(src)], capture_output=True, timeout=30)
            matched = (zr.returncode == gr.returncode) and (zr.stdout == gr.stdout)
            diff_info = {
                "compared_go": True,
                "zerogo_exit": zr.returncode,
                "go_exit": gr.returncode,
                "stdout_sha256": sha256_bytes(zr.stdout),
                "matched": matched,
            }
            if not matched:
                print(
                    f"receipt: differential gate FAILED (zerogo rc={zr.returncode}, go rc={gr.returncode})",
                    file=sys.stderr,
                )
                return 1

        # 4. Verify-before-publish: atomically publish artifact now that all gates passed
        os.replace(staging, out_bin)

        zg_sha, _ = sha256_file(zerogo)
        art_sha, art_sz = sha256_file(out_bin)
        sources = collect_sources(src)
        tree_sha = compute_tree_hash(sources)

        payload = {
            "schema": SCHEMA,
            "timestamp_utc": datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ"),
            "git_rev": git_rev(zerogo.parent),
            "zerogo_version": build_json.get("version", "unknown"),
            "zerogo_sha256": zg_sha,
            "target": args.target,
            "source_tree_sha256": tree_sha,
            "source_files": sources,
            "artifact": {
                "path": str(out_bin),
                "sha256": art_sha,
                "bytes": art_sz,
            },
            "build": {
                "binary_bytes": build_json.get("binary_bytes", art_sz),
                "tv_rup": build_json.get("tv_rup", {}),
                "gpu_eligible_funcs": build_json.get("gpu_eligible_funcs", 0),
                "phases_ms": build_json.get("phases_ms", {}),
                "memory": build_json.get("memory", {}),
            },
            "verify": {
                "kernel_funcs_checked": verify_json.get("kernel_funcs_checked", 0),
                "bmc": verify_json.get("bmc", {}),
                "tv_rup": verify_json.get("tv_rup", {}),
                "lineage_count": verify_json.get("lineage_count", 0),
                "proof_path": verify_json.get("proof_path", {}),
            },
            "differential": diff_info,
        }
        payload["receipt_sha256"] = compute_receipt_hash(payload)

        tmp_r = receipt_path.with_name(receipt_path.name + ".staging")
        tmp_r.write_text(json.dumps(payload, indent=2, sort_keys=True) + "\n", encoding="utf-8")
        os.replace(tmp_r, receipt_path)

        mem = payload["build"]["memory"]
        print(
            f"PASS receipt published: {receipt_path} "
            f"(artifact={art_sz}B sha256={art_sha[:12]}.. heap_sites={mem.get('remaining_heap_sites', '?')} "
            f"tv_rup={payload['verify']['tv_rup'].get('proven', 0)}/{payload['verify']['tv_rup'].get('checked', 0)})"
        )
        return 0
    finally:
        if staging.exists():
            staging.unlink()


def cmd_verify(args: argparse.Namespace) -> int:
    receipt_path = Path(args.receipt).resolve()
    if not receipt_path.is_file():
        print(f"FAIL receipt not found: {receipt_path}", file=sys.stderr)
        return 2
    try:
        payload = json.loads(receipt_path.read_text(encoding="utf-8"))
    except Exception as e:
        print(f"FAIL invalid JSON in receipt: {e}", file=sys.stderr)
        return 1

    if payload.get("schema") != SCHEMA:
        print(f"FAIL unsupported schema: {payload.get('schema')}", file=sys.stderr)
        return 1

    # 1. Verify receipt self-hash
    want_rhash = payload.get("receipt_sha256", "")
    got_rhash = compute_receipt_hash(payload)
    if want_rhash != got_rhash:
        print(f"FAIL receipt_sha256 mismatch: want={want_rhash} got={got_rhash}", file=sys.stderr)
        return 1

    # 2. Verify artifact hash & size
    art = payload.get("artifact", {})
    art_path = Path(art.get("path", ""))
    if not art_path.is_file():
        print(f"FAIL artifact missing: {art_path}", file=sys.stderr)
        return 1
    got_asha, got_asz = sha256_file(art_path)
    if got_asha != art.get("sha256") or got_asz != art.get("bytes"):
        print(
            f"FAIL artifact hash/size mismatch: want=({art.get('sha256')}, {art.get('bytes')}) "
            f"got=({got_asha}, {got_asz})",
            file=sys.stderr,
        )
        return 1

    # 3. Verify all source files & tree hash
    sources = payload.get("source_files", [])
    recomputed = []
    for s in sources:
        sp = Path(s["path"])
        if not sp.is_file():
            print(f"FAIL source missing: {sp}", file=sys.stderr)
            return 1
        d, sz = sha256_file(sp)
        if d != s["sha256"] or sz != s["bytes"]:
            print(f"FAIL source modified: {sp}", file=sys.stderr)
            return 1
        recomputed.append({"path": s["path"], "sha256": d, "bytes": sz})
    got_tree = compute_tree_hash(recomputed)
    if got_tree != payload.get("source_tree_sha256"):
        print(f"FAIL source_tree_sha256 mismatch", file=sys.stderr)
        return 1

    # 4. Verify proof gates recorded in receipt
    v = payload.get("verify", {})
    if v.get("bmc", {}).get("counterexamples", 1) != 0:
        print("FAIL receipt records BMC counterexamples", file=sys.stderr)
        return 1
    if v.get("tv_rup", {}).get("failed", 1) != 0:
        print("FAIL receipt records RUP-TV failures", file=sys.stderr)
        return 1
    if not v.get("proof_path", {}).get("valid", False):
        print("FAIL receipt records invalid proof path", file=sys.stderr)
        return 1
    if payload.get("differential", {}).get("compared_go") and not payload["differential"].get("matched"):
        print("FAIL receipt records differential mismatch", file=sys.stderr)
        return 1

    print(
        f"PASS receipt verified: {receipt_path.name} "
        f"(artifact={got_asz}B sha256={got_asha[:12]}.. sources={len(sources)} receipt_sha256={got_rhash[:12]}..)"
    )
    return 0


def main() -> int:
    ap = argparse.ArgumentParser(description="ZeroGo Proof Card (receipt.json) generator & verifier")
    sub = ap.add_subparsers(dest="cmd", required=True)

    g = sub.add_parser("generate", help="Verify-before-publish build and emit receipt.json")
    g.add_argument("--zerogo", default="./bin/zerogo")
    g.add_argument("--target", default="linux-amd64")
    g.add_argument("--no-heap", action="store_true")
    g.add_argument("--compare-go", action="store_true")
    g.add_argument("--source", required=True)
    g.add_argument("--output", required=True)
    g.add_argument("--receipt", required=True)
    g.set_defaults(func=cmd_generate)

    v = sub.add_parser("verify", help="Independently verify receipt.json and all hashes")
    v.add_argument("receipt")
    v.set_defaults(func=cmd_verify)

    args = ap.parse_args()
    return args.func(args)


if __name__ == "__main__":
    sys.exit(main())
