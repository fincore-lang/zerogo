#!/usr/bin/env python3
"""Fetch upstream Go stdlib tarball (pinned in go_stdlib.json), apply ZeroGo
overlays from std/, filter by Go build tags, LZ4-compress each file, and pack
everything into gostd/std.bin (ZGZ3 binary archive) for single-exe embedding.

Each file carries a mask of the target profiles it belongs to (PROFILES below,
mirrored by golex.Profile.StdBit). The standard library never sees the `gc`
tag: ZeroGo implements it without the assembly of gc.

Zero dependency on a pre-installed Go toolchain or third-party Python packages.
To upgrade Go (e.g. 1.27.5 -> 1.27.6), update go_stdlib.json and re-run `make build`.
"""
import hashlib
import json
import os
import re
import struct
import sys
import tarfile
import urllib.request

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
CONFIG_PATH = os.path.join(ROOT, "go_stdlib.json")
OVERLAY_DIR = os.path.join(ROOT, "std")
CACHE_DIR = os.path.join(ROOT, ".cache")
OUT_FILE = os.path.join(ROOT, "gostd", "std.bin")

KNOWN_GOOS = {
    "linux", "windows", "darwin", "freebsd", "openbsd", "netbsd", "dragonfly",
    "solaris", "illumos", "aix", "plan9", "js", "wasip1", "android", "ios", "hurd",
    "zos", "nacl",
}  # ZeroGo's GOOS=none is only a //go:build tag: *_none.go files exist upstream

# Target profiles: (std bit, GOOS, GOARCH, unix, extra tags). Keep in sync with
# golex.ProfileFor. ZeroGo's data model is 64-bit on every target, so targets
# without a Go port of their own keep GOARCH=amd64 for now.
PROFILES = [
    (0, "linux", "amd64", True, ()),                     # linux-amd64, windows-amd64, wgsl
    (1, "linux", "arm64", True, ()),                     # linux-arm64
    (2, "linux", "riscv64", True, ()),                   # linux-riscv64
    (3, "wasip1", "wasm", False, ()),                    # wasm32
    (4, "none", "amd64", False, ("baremetal", "rp2040")),  # rp2040
    (5, "none", "amd64", False, ("baremetal", "avr")),     # avr
]
KNOWN_GOARCH = {
    "amd64", "arm64", "386", "arm", "wasm", "ppc64", "ppc64le", "riscv64",
    "s390x", "mips", "mipsle", "mips64", "mips64le", "loong64",
    "amd64p32", "armbe", "arm64be", "mips64p32", "mips64p32le", "ppc", "riscv",
    "s390", "sparc", "sparc64",
}

TOKEN_RE = re.compile(r"\s*(&&|\|\||!|\(|\)|[A-Za-z0-9_.]+)")


def tags_for_profile(go_ver: str, prof) -> set:
    _, goos, goarch, unix, extra = prof
    parts = go_ver.split(".")
    minor = int(parts[1]) if len(parts) >= 2 and parts[1].isdigit() else 27
    tags = {goos, goarch, "purego", "math_big_pure_go", "netgo", "zerogo"} | set(extra)
    if unix:
        tags.add("unix")
    return tags | {f"go1.{m}" for m in range(1, minor + 1)}


def active_tags_for_version(go_ver: str) -> set:
    """Tags of profile 0 (linux-amd64)."""
    return tags_for_profile(go_ver, PROFILES[0])


def profile_tag_sets(go_ver: str):
    return [(prof[0], tags_for_profile(go_ver, prof)) for prof in PROFILES]


def eval_build_expr(expr: str, active_tags: set) -> bool:
    tokens = TOKEN_RE.findall(expr)
    pos = 0

    def parse_or() -> bool:
        nonlocal pos
        v = parse_and()
        while pos < len(tokens) and tokens[pos] == "||":
            pos += 1
            rhs = parse_and()
            v = v or rhs
        return v

    def parse_and() -> bool:
        nonlocal pos
        v = parse_not()
        while pos < len(tokens) and tokens[pos] == "&&":
            pos += 1
            rhs = parse_not()
            v = v and rhs
        return v

    def parse_not() -> bool:
        nonlocal pos
        if pos < len(tokens) and tokens[pos] == "!":
            pos += 1
            return not parse_not()
        if pos < len(tokens) and tokens[pos] == "(":
            pos += 1
            v = parse_or()
            if pos < len(tokens) and tokens[pos] == ")":
                pos += 1
            return v
        if pos < len(tokens):
            tok = tokens[pos]
            pos += 1
            return tok in active_tags
        return True

    return parse_or() if tokens else True


def matches_filename_constraints(rel_path: str, active_tags: set) -> bool:
    base = os.path.basename(rel_path)
    if base.endswith(".go"):
        base = base[:-3]
    parts = base.split("_")
    if len(parts) < 2:
        return True
    last = parts[-1]
    if last in KNOWN_GOARCH:
        if last not in active_tags:
            return False
        if len(parts) >= 3 and parts[-2] in KNOWN_GOOS and parts[-2] not in active_tags:
            return False
        return True
    if last in KNOWN_GOOS:
        return last in active_tags
    return True


def matches_build_tags(rel_path: str, data: bytes, active_tags: set) -> bool:
    if not matches_filename_constraints(rel_path, active_tags):
        return False
    for raw_line in data.splitlines()[:256]:
        line = raw_line.strip()
        if not line:
            continue
        if line.startswith(b"//"):
            if line.startswith(b"//go:build ") or line.startswith(b"//go:build\t"):
                expr = line[11:].decode("utf-8", errors="ignore")
                if not eval_build_expr(expr, active_tags):
                    return False
            continue
        if line.startswith(b"/*"):
            continue
        break
    return True


def lz4_compress_block(src: bytes) -> bytes:
    """Standard LZ4 raw block compressor (pure Python, fast hash-table)."""
    n = len(src)
    if n < 13:
        return src
    out = bytearray()
    ht = {}
    anchor = 0
    ip = 0
    limit = n - 5
    mflimit = n - 12

    def emit_len(val: int):
        while val >= 255:
            out.append(255)
            val -= 255
        out.append(val)

    while ip <= mflimit:
        key = src[ip : ip + 4]
        ref = ht.get(key, -1)
        ht[key] = ip
        if ref < 0 or ip - ref > 65535 or src[ref : ref + 4] != key:
            ip += 1
            continue
        # Found match of >= 4 bytes
        lit_len = ip - anchor
        ml = 4
        while ip + ml < limit and src[ref + ml] == src[ip + ml]:
            ml += 1
        tok_lit = lit_len if lit_len < 15 else 15
        tok_mat = (ml - 4) if (ml - 4) < 15 else 15
        out.append((tok_lit << 4) | tok_mat)
        if lit_len >= 15:
            emit_len(lit_len - 15)
        if lit_len:
            out.extend(src[anchor:ip])
        off = ip - ref
        out.append(off & 0xFF)
        out.append((off >> 8) & 0xFF)
        if ml - 4 >= 15:
            emit_len(ml - 4 - 15)
        ip += ml
        anchor = ip

    # Trailing literals (mandatory in LZ4 block)
    lit_len = n - anchor
    tok_lit = lit_len if lit_len < 15 else 15
    out.append(tok_lit << 4)
    if lit_len >= 15:
        emit_len(lit_len - 15)
    out.extend(src[anchor:n])
    return bytes(out) if len(out) < n else src


def lz4_decompress_block(comp: bytes, raw_len: int) -> bytes:
    """Reference LZ4 raw block decoder used to self-verify every packed entry."""
    if len(comp) == raw_len:
        return comp
    out = bytearray()
    ip = 0
    n = len(comp)
    while ip < n:
        tok = comp[ip]
        ip += 1
        lit_len = tok >> 4
        if lit_len == 15:
            while ip < n:
                b = comp[ip]
                ip += 1
                lit_len += b
                if b != 255:
                    break
        out.extend(comp[ip : ip + lit_len])
        ip += lit_len
        if ip >= n:
            break
        off = comp[ip] | (comp[ip + 1] << 8)
        ip += 2
        if off == 0 or off > len(out):
            raise ValueError(f"bad LZ4 offset {off} at out={len(out)}")
        ml = (tok & 0x0F) + 4
        if (tok & 0x0F) == 15:
            while ip < n:
                b = comp[ip]
                ip += 1
                ml += b
                if b != 255:
                    break
        for _ in range(ml):
            out.append(out[-off])
    if len(out) != raw_len:
        raise ValueError(f"LZ4 length mismatch: got {len(out)}, want {raw_len}")
    return bytes(out)


def verify_sha256(path: str, expected: str) -> bool:
    h = hashlib.sha256()
    with open(path, "rb") as f:
        while True:
            chunk = f.read(1 << 20)
            if not chunk:
                break
            h.update(chunk)
    got = h.hexdigest()
    if expected and got != expected:
        raise RuntimeError(
            f"SHA-256 mismatch for {path}:\n  got:  {got}\n  want: {expected}"
        )
    return True


def ensure_go_tarball(cfg: dict) -> str:
    env_tb = os.environ.get("ZEROGO_GO_TARBALL", "").strip()
    if env_tb:
        if not os.path.isfile(env_tb):
            raise RuntimeError(f"ZEROGO_GO_TARBALL does not exist: {env_tb}")
        verify_sha256(env_tb, cfg.get("src_sha256", ""))
        return env_tb

    ver = cfg["go_version"]
    url = cfg["src_url"]
    sha = cfg.get("src_sha256", "")
    os.makedirs(CACHE_DIR, exist_ok=True)
    dest = os.path.join(CACHE_DIR, f"go{ver}.src.tar.gz")
    if os.path.isfile(dest):
        try:
            verify_sha256(dest, sha)
            return dest
        except RuntimeError:
            os.remove(dest)

    print(f"pack_std: downloading Go {ver} stdlib from {url} ...", flush=True)
    tmp = dest + ".part"
    req = urllib.request.Request(url, headers={"User-Agent": "zerogo-pack-std/1.0"})
    with urllib.request.urlopen(req, timeout=120) as resp, open(tmp, "wb") as out:
        while True:
            chunk = resp.read(1 << 18)
            if not chunk:
                break
            out.write(chunk)
    verify_sha256(tmp, sha)
    os.replace(tmp, dest)
    return dest


def load_upstream_from_tarball(tar_path: str, replace_pkgs: set, exclude_files: set, active_tags: set, include_files: set, generic_packages=()):
    entries, _, skipped = load_upstream_masked(
        tar_path, replace_pkgs, exclude_files, [(0, active_tags)], include_files, generic_packages)
    return entries, skipped


def load_upstream_masked(tar_path: str, replace_pkgs: set, exclude_files: set, tag_sets, include_files: set, generic_packages=()):
    """Read the tarball once; masks[rel] has bit i set if profile i keeps the file."""
    entries = {}
    masks = {}
    skipped = 0
    with tarfile.open(tar_path, "r:gz") as tf:
        for member in tf:
            if not member.isfile():
                continue
            name = member.name
            if not name.startswith("go/src/") or not name.endswith(".go"):
                continue
            rel = name[len("go/src/") :]
            if (
                rel.endswith("_test.go")
                or rel.startswith("cmd/")
                or "/testdata/" in ("/" + rel)
                or any(seg.startswith("_") or seg.startswith(".") for seg in rel.split("/")[:-1])
                or rel in exclude_files
            ):
                continue
            pkg = os.path.dirname(rel)
            if not pkg or (pkg in replace_pkgs and rel not in include_files):
                continue
            f = tf.extractfile(member)
            if f is None:
                continue
            data = f.read()
            # Use upstream generic implementations when the native files require Go assembly.
            mask = 0
            for bit, active_tags in tag_sets:
                tags = active_tags - KNOWN_GOARCH if pkg in generic_packages else active_tags
                if matches_build_tags(rel, data, tags):
                    mask |= 1 << bit
            if mask == 0:
                skipped += 1
                continue
            entries[rel] = data
            masks[rel] = mask
    return entries, masks, skipped


def apply_overlays(entries: dict, active_tags: set):
    return apply_overlays_masked(entries, {}, [(0, active_tags)])


def apply_overlays_masked(entries: dict, masks: dict, tag_sets):
    overlay_count = 0
    if not os.path.isdir(OVERLAY_DIR):
        return overlay_count
    for dirpath, _, filenames in os.walk(OVERLAY_DIR):
        for fn in sorted(filenames):
            if not fn.endswith(".go") or fn.endswith("_test.go"):
                continue
            full = os.path.join(dirpath, fn)
            rel = os.path.relpath(full, OVERLAY_DIR).replace(os.sep, "/")
            with open(full, "rb") as f:
                data = f.read()
            mask = 0
            for bit, active_tags in tag_sets:
                if matches_build_tags(rel, data, active_tags):
                    mask |= 1 << bit
            if mask == 0:
                continue
            if rel in entries and entries[rel] != data:
                raise RuntimeError(f"Overlay would overwrite upstream source: {rel}")
            entries[rel] = data
            masks[rel] = mask
            overlay_count += 1
    return overlay_count


def main() -> None:
    with open(CONFIG_PATH, "r", encoding="utf-8") as f:
        cfg = json.load(f)

    ver = cfg["go_version"]
    tag_sets = profile_tag_sets(ver)
    replace_pkgs = set(cfg.get("replace_packages", []))
    exclude_files = set(cfg.get("exclude_files", []))

    tar_path = ensure_go_tarball(cfg)
    include_files = set(cfg.get("include_files", []))
    entries, masks, skipped = load_upstream_masked(
        tar_path, replace_pkgs, exclude_files, tag_sets, include_files, cfg.get("generic_packages", ())
    )
    missing = include_files.difference(entries)
    if missing:
        raise RuntimeError(f"Missing requested upstream files: {sorted(missing)}")
    overlay_cnt = apply_overlays_masked(entries, masks, tag_sets)

    # Group files by package (sorted by package name, then path) so each package's
    # entries are contiguous and directly addressable via the ZGZ4 package index.
    by_pkg = {}
    for rel, raw in entries.items():
        pkg = os.path.dirname(rel)
        by_pkg.setdefault(pkg, []).append((rel, raw))
    sorted_pkgs = sorted(by_pkg.keys())

    # Build file records first so we know each package's exact relative offset.
    files_buf = bytearray()
    pkg_records = []  # (pkg_bytes, rel_file_off, file_cnt)
    total_raw = 0
    total_comp = 0
    total_files = 0
    for pkg in sorted_pkgs:
        items = sorted(by_pkg[pkg], key=lambda kv: kv[0])
        rel_off = len(files_buf)
        for rel, raw in items:
            pb = rel.encode("utf-8")
            comp = lz4_compress_block(raw)
            if lz4_decompress_block(comp, len(raw)) != raw:
                raise RuntimeError(f"LZ4 verification failed for {rel}")
            files_buf.extend(struct.pack("<I", len(pb)))
            files_buf.extend(pb)
            files_buf.extend(struct.pack("<III", len(raw), len(comp), masks[rel]))
            files_buf.extend(comp)
            total_raw += len(raw)
            total_comp += len(comp)
            total_files += 1
        pkg_records.append((pkg.encode("utf-8"), rel_off, len(items)))

    # ZGZ4 layout:
    #   [4B "ZGZ4"][u32 fileCount][u32 pkgCount][u32 filesOff]
    #   pkgCount * [u32 nameOff][u32 nameLen][u32 firstFileOff][u32 fileCnt]
    #   pkgNames blob
    #   files blob (at filesOff)
    header_size = 16
    index_size = len(pkg_records) * 16
    names_base = header_size + index_size
    names_buf = bytearray()
    name_spans = []
    for pbytes, _, _ in pkg_records:
        noff = names_base + len(names_buf)
        names_buf.extend(pbytes)
        name_spans.append((noff, len(pbytes)))
    files_off = names_base + len(names_buf)

    buf = bytearray()
    buf.extend(b"ZGZ4")
    buf.extend(struct.pack("<III", total_files, len(pkg_records), files_off))
    for (_, rel_off, fcnt), (noff, nlen) in zip(pkg_records, name_spans):
        buf.extend(struct.pack("<IIII", noff, nlen, files_off + rel_off, fcnt))
    buf.extend(names_buf)
    buf.extend(files_buf)

    os.makedirs(os.path.dirname(OUT_FILE), exist_ok=True)
    with open(OUT_FILE, "wb") as f:
        f.write(buf)
    print(
        f"pack_std: Go {ver} ({total_files} files across {len(sorted_pkgs)} pkgs, "
        f"{overlay_cnt} overlay files, {skipped} skipped by tags) -> "
        f"{OUT_FILE} ({len(buf)/1024/1024:.2f} MiB LZ4 vs {total_raw/1024/1024:.2f} MiB raw)"
    )


if __name__ == "__main__":
    main()
