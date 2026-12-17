#!/usr/bin/env python3
"""Compare the packed Go sources byte for byte with the pinned distribution."""
import argparse
import json
from pathlib import Path
import struct

import pack_std


def unpack(data):
    if data[:4] != b"ZGZ4":
        raise ValueError("invalid archive header")
    pos = 4

    def number():
        nonlocal pos
        value, = struct.unpack_from("<I", data, pos)
        pos += 4
        return value

    def take(size):
        nonlocal pos
        pos += size
        if pos > len(data):
            raise ValueError("truncated archive")
        return data[pos-size:pos]

    file_cnt = number()
    _pkg_cnt = number()
    files_off = number()
    if files_off > len(data):
        raise ValueError("invalid filesOff")
    pos = files_off

    files = {}
    for _ in range(file_cnt):
        name = take(number()).decode()
        if name in files:
            raise ValueError(f"duplicate entry {name}")
        raw_len = number()
        comp_len = number()
        mask = number()
        content = pack_std.lz4_decompress_block(take(comp_len), raw_len)
        if mask & 1:  # the audit compares profile 0 (linux-amd64)
            files[name] = content
    if pos != len(data):
        raise ValueError("trailing archive data")
    return files


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--strict", action="store_true",
                        help="also fail for declared substitutions and omissions")
    args = parser.parse_args()
    cfg = json.loads(Path(pack_std.CONFIG_PATH).read_text())
    tags = pack_std.active_tags_for_version(cfg["go_version"])
    upstream, _ = pack_std.load_upstream_from_tarball(
        pack_std.ensure_go_tarball(cfg), set(), set(), tags, set(), cfg["generic_packages"])
    actual = unpack(Path(pack_std.OUT_FILE).read_bytes())
    excluded = set(cfg["exclude_files"])
    included = set(cfg["include_files"])
    replaced = set(cfg["replace_packages"])
    expected = {p: data for p, data in upstream.items() if p not in excluded
                and (p.rsplit("/", 1)[0] not in replaced or p in included)}
    if included - expected.keys():
        raise SystemExit(f"missing required originals {sorted(included - expected.keys())}")
    local = {}
    pack_std.apply_overlays(local, tags)
    runtime = {p for p in local if p.startswith(("internal/zfiber/", "internal/zsys/", "internal/zrun/"))}
    allowed = replaced | {p.rsplit("/", 1)[0] for p in excluded}
    for p in local.keys() - runtime:
        if p in expected or p.rsplit("/", 1)[0] not in allowed:
            raise SystemExit(f"undeclared overlay {p}")
    expected.update(local)
    errors = sorted(p for p in actual.keys() | expected.keys()
                    if actual.get(p) != expected.get(p))
    if errors:
        raise SystemExit(f"archive differs from declared inputs {errors}")
    originals = {p for p in actual if upstream.get(p) == actual[p]}
    compat = actual.keys() - originals - runtime
    missing = upstream.keys() - actual.keys()
    print(f"Go {cfg['go_version']}: {len(originals)} original, {len(compat)} compatibility, "
          f"{len(runtime)} ZeroGo runtime, {len(actual)} packed, {len(missing)} omitted")
    for p in sorted(compat):
        print("replaced" if p in upstream else "added", p)
    if args.strict and (compat or missing):
        raise SystemExit("standard library substitutions or omissions remain")


if __name__ == "__main__":
    main()
