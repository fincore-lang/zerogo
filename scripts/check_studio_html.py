#!/usr/bin/env python3
"""Smoke test for `zerogo audit --html` and `zerogo studio`."""
import json
import os
import re
import signal
import subprocess
import sys
import tempfile
import time
import urllib.request

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
BIN = os.path.join(ROOT, "bin", "zerogo")


def extract_inline_json(html_text: str) -> dict:
    m = re.search(r"const INLINE_DATA = (\{.*?\});\s*\nlet DATA", html_text, re.S)
    assert m, "INLINE_DATA JSON payload not found in generated HTML"
    assert "<script src=" not in html_text, "HTML report must have zero external JS dependencies"
    assert "<link rel=" not in html_text, "HTML report must have zero external CSS dependencies"
    raw = m.group(1).replace("<\\/", "</")
    return json.loads(raw)


def check_html(src_rel: str, expect_proven: bool):
    with tempfile.NamedTemporaryFile(suffix=".html", delete=False) as tf:
        out_html = tf.name
    try:
        res = subprocess.run(
            [BIN, "audit", "--html", out_html, src_rel],
            cwd=ROOT,
            capture_output=True,
            text=True,
            check=True,
        )
        with open(out_html, "r", encoding="utf-8") as f:
            html_text = f.read()
        assert "<!DOCTYPE html>" in html_text and "ZeroGo Memory Studio" in html_text
        bundle = extract_inline_json(html_text)
        audit = bundle["audit"]
        sizing = audit["sizing"]
        tiers = audit["tiers"]
        sources = bundle["sources"]
        assert len(sources) >= 1, f"expected embedded local source for {src_rel}"
        assert sizing["maxFibers"] >= 16384, f"expected maxFibers >= 16384, got {sizing['maxFibers']}"
        assert sizing["maxPollFDs"] >= 16384, f"expected maxPollFDs >= 16384, got {sizing['maxPollFDs']}"
        if expect_proven:
            assert sizing["boundedMemoryStatus"] == "proven", f"expected proven Max RAM for {src_rel}"
            assert sizing["estimatedMaxRam"] is not None and sizing["estimatedMaxRam"] > 0
            assert tiers["final_heap_ops"] == 0
        else:
            assert len(audit["allocs"]) > 0, "expected allocs[] entries"
            assert any(a["scope"] == "local" for a in audit["allocs"]) or any(d["scope"] == "local" for d in audit["diags"])
            assert all("callChain" in a and "actionHint" in a and "scope" in a for a in audit["allocs"])
            assert len(audit["spawns"]) > 0, "expected spawns[] entries"
        print(f"PASS audit --html {src_rel} (bytes={len(html_text)}, sources={len(sources)}, allocs={len(audit['allocs'])}, status={sizing['boundedMemoryStatus']})")
    finally:
        if os.path.exists(out_html):
            os.remove(out_html)


def check_live_studio():
    port = 17709
    proc = subprocess.Popen(
        [BIN, "studio", f"--port={port}", "examples/hello.go"],
        cwd=ROOT,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        text=True,
    )
    try:
        base = f"http://127.0.0.1:{port}"
        for _ in range(30):
            try:
                with urllib.request.urlopen(base + "/", timeout=1) as r:
                    html_body = r.read().decode("utf-8")
                    assert r.status == 200 and "ZeroGo Memory Studio" in html_body
                break
            except Exception:
                time.sleep(0.1)
        else:
            raise AssertionError("zerogo studio did not respond on /")
        with urllib.request.urlopen(base + "/api/audit", timeout=2) as r:
            bundle = json.loads(r.read().decode("utf-8"))
            assert bundle["audit"]["sizing"]["boundedMemoryStatus"] == "proven"
            assert len(bundle["sources"]) >= 1
        with urllib.request.urlopen(base + "/api/fingerprint", timeout=2) as r:
            fp = r.read().decode("utf-8").strip()
            assert fp.isdigit()
        print(f"PASS zerogo studio live HTTP (/ + /api/audit + /api/fingerprint={fp})")
    finally:
        proc.send_signal(signal.SIGTERM)
        try:
            proc.wait(timeout=3)
        except subprocess.TimeoutExpired:
            proc.kill()


def main():
    check_html("examples/hello.go", expect_proven=True)
    check_html("examples/echo_server/main.go", expect_proven=False)
    check_live_studio()


if __name__ == "__main__":
    main()
