#!/usr/bin/env python3
"""
ZeroGo Isolated Guest Runner (Roadmap 14.6).

Runs a compiled binary inside a disposable Linux sandbox with:
  - Optional network + user namespace isolation (`unshare --user --net`)
  - Strict POSIX resource limits (`RLIMIT_CPU`, `RLIMIT_AS`, `RLIMIT_FSIZE`,
    `RLIMIT_NOFILE`, `RLIMIT_CORE=0`)
  - Disposable temporary working directory and scrubbed environment
  - Process-group wall-clock timeout with guaranteed SIGKILL cleanup
  - Structured JSON execution report (`zerogo-sandbox-v1`)

Usage:
  python3 scripts/sandbox_run.py --json --cpu 5 --mem-mb 512 --timeout 5 -- /tmp/prog arg1
"""

from __future__ import annotations

import argparse
import json
import os
import resource
import shutil
import signal
import subprocess
import sys
import tempfile
import time
from typing import List, Optional


def probe_unshare_net() -> bool:
    if shutil.which("unshare") is None:
        return False
    try:
        p = subprocess.run(
            ["unshare", "--user", "--net", "--map-root-user", "/bin/true"],
            capture_output=True,
            timeout=3.0,
        )
        return p.returncode == 0
    except Exception:
        return False


def run_sandboxed(
    cmd: List[str],
    cpu_sec: int = 5,
    mem_mb: int = 512,
    fsize_mb: int = 16,
    nofile: int = 64,
    wall_timeout: float = 5.0,
    isolate_net: bool = True,
    strict_net: bool = False,
) -> dict:
    bin_path = os.path.abspath(cmd[0])
    if not os.path.exists(bin_path):
        raise FileNotFoundError(f"binary not found: {bin_path}")

    use_unshare = isolate_net and probe_unshare_net()
    if strict_net and not use_unshare:
        raise RuntimeError("strict network isolation requested, but unprivileged `unshare --user --net` is unavailable")

    exec_cmd = [bin_path] + cmd[1:]
    if use_unshare:
        exec_cmd = ["unshare", "--user", "--net", "--map-root-user", "--"] + exec_cmd

    mem_bytes = mem_mb * 1024 * 1024
    fsize_bytes = fsize_mb * 1024 * 1024

    def apply_limits() -> None:
        os.setsid()
        resource.setrlimit(resource.RLIMIT_CPU, (cpu_sec, cpu_sec))
        resource.setrlimit(resource.RLIMIT_AS, (mem_bytes, mem_bytes))
        resource.setrlimit(resource.RLIMIT_FSIZE, (fsize_bytes, fsize_bytes))
        resource.setrlimit(resource.RLIMIT_NOFILE, (nofile, nofile))
        resource.setrlimit(resource.RLIMIT_CORE, (0, 0))

    t0 = time.monotonic()
    timed_out = False
    stdout = ""
    stderr = ""
    rc = -1
    max_rss_kb = 0

    with tempfile.TemporaryDirectory(prefix="zgo_sandbox_") as td:
        clean_env = {
            "PATH": "/usr/bin:/bin",
            "HOME": td,
            "TMPDIR": td,
            "LANG": "C",
        }
        proc = subprocess.Popen(
            exec_cmd,
            cwd=td,
            env=clean_env,
            stdin=subprocess.DEVNULL,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            text=True,
            preexec_fn=apply_limits,
        )
        try:
            stdout, stderr = proc.communicate(timeout=wall_timeout)
            rc = proc.returncode
        except subprocess.TimeoutExpired:
            timed_out = True
            try:
                os.killpg(proc.pid, signal.SIGKILL)
            except ProcessLookupError:
                pass
            stdout, stderr = proc.communicate()
            rc = -9
        try:
            ru = resource.getrusage(resource.RUSAGE_CHILDREN)
            max_rss_kb = int(ru.ru_maxrss)
        except Exception:
            max_rss_kb = 0

    elapsed_ms = int((time.monotonic() - t0) * 1000)
    return {
        "schema": "zerogo-sandbox-v1",
        "ok": (not timed_out) and (rc == 0),
        "exit_code": rc,
        "timed_out": timed_out,
        "elapsed_ms": elapsed_ms,
        "max_rss_kb": max_rss_kb,
        "net_isolated": use_unshare,
        "limits": {
            "cpu_sec": cpu_sec,
            "mem_mb": mem_mb,
            "fsize_mb": fsize_mb,
            "nofile": nofile,
            "wall_timeout_sec": wall_timeout,
        },
        "stdout": stdout,
        "stderr": stderr,
    }


def main() -> int:
    ap = argparse.ArgumentParser(description="ZeroGo isolated guest runner (Roadmap 14.6)")
    ap.add_argument("--cpu", type=int, default=5, help="RLIMIT_CPU seconds")
    ap.add_argument("--mem-mb", type=int, default=512, help="RLIMIT_AS limit in MiB")
    ap.add_argument("--fsize-mb", type=int, default=16, help="RLIMIT_FSIZE limit in MiB")
    ap.add_argument("--nofile", type=int, default=64, help="RLIMIT_NOFILE limit")
    ap.add_argument("--timeout", type=float, default=5.0, help="Wall-clock timeout seconds")
    ap.add_argument("--no-net-ns", action="store_true", help="Disable unshare network namespace")
    ap.add_argument("--strict-net", action="store_true", help="Fail closed if net namespace is unavailable")
    ap.add_argument("--json", action="store_true", help="Emit structured JSON report")
    ap.add_argument("cmd", nargs=argparse.REMAINDER, help="Binary and arguments (after --)")
    args = ap.parse_args()

    cmd = args.cmd
    if cmd and cmd[0] == "--":
        cmd = cmd[1:]
    if not cmd:
        print("usage: sandbox_run.py [options] -- <binary> [args...]", file=sys.stderr)
        return 2

    try:
        rep = run_sandboxed(
            cmd=cmd,
            cpu_sec=args.cpu,
            mem_mb=args.mem_mb,
            fsize_mb=args.fsize_mb,
            nofile=args.nofile,
            wall_timeout=args.timeout,
            isolate_net=not args.no_net_ns,
            strict_net=args.strict_net,
        )
    except Exception as e:
        if args.json:
            print(json.dumps({"schema": "zerogo-sandbox-v1", "ok": False, "error": str(e)}))
        else:
            print(f"sandbox error: {e}", file=sys.stderr)
        return 2

    if args.json:
        print(json.dumps(rep, indent=2))
    else:
        if rep["stdout"]:
            sys.stdout.write(rep["stdout"])
        if rep["stderr"]:
            sys.stderr.write(rep["stderr"])
    return 0 if rep["ok"] else (124 if rep["timed_out"] else (rep["exit_code"] if rep["exit_code"] > 0 else 1))


if __name__ == "__main__":
    sys.exit(main())
