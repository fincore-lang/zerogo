"""Exercise ZeroGo code on FinCore's Linux amd64 std/fiber workers."""

import argparse
from pathlib import Path
import struct
import subprocess
import tempfile


ROOT = Path(__file__).resolve().parents[1]
SOURCES = ROOT / "testdata/fiber"


def worker_sections(directory):
    # Keep ZeroGo's absolute addresses, including globals and read-only data.
    # Place the FinCore host above them. Neither executable needs a loader.
    data = (directory / "worker").read_bytes()
    if data[:6] != b"\x7fELF\x02\x01" or struct.unpack_from("<HH", data, 16) != (2, 62):
        raise ValueError("Expected a Linux x86-64 executable")
    offset, = struct.unpack_from("<Q", data, 32)
    stride, count = struct.unpack_from("<HH", data, 54)
    flags = []
    with (directory / "segments.s").open("w") as out:
        for i in range(count):
            kind, mode, start, addr, _, size, memory, _ = struct.unpack_from(
                "<II6Q", data, offset + i * stride
            )
            if kind != 1:
                continue
            section = f".worker{i}"
            flags.append(f"--section-start={section}={addr:#x}")
            if mode == 5 and size == memory:
                print(f'.section {section},"ax"\n.incbin "worker",{start},{size}', file=out)
            elif mode == 6 and size == 0:
                print(f'.section {section},"aw",@nobits\n.zero {memory}', file=out)
            else:
                raise ValueError("Unexpected ZeroGo load segment")
    symbols = subprocess.check_output(["nm", "worker"], cwd=directory, text=True)
    for name in ("Worker", "_zg_init"):
        address, = [line.split()[0] for line in symbols.splitlines() if line.endswith(" T " + name)]
        flags.append(f"--defsym={name}=0x{address}")
    return flags


def check(directory, fincore):
    def run(*args):
        subprocess.run(args, cwd=directory, check=True, timeout=60)

    run(ROOT / "bin/zerogo", "build", "--no-heap", "-g", "-o", "worker", SOURCES / "worker.go")
    run(fincore / "bin/finc", "build", "--emit-asm", "host.s", "-o", "host", SOURCES / "host.fc")
    flags = worker_sections(directory)
    runtime = fincore / "runtime/linux_amd64"
    objects = []
    for source in (directory / "host.s", directory / "segments.s", SOURCES / "bridge.s",
                   runtime / "sys.s", runtime / "effect.s"):
        obj = source.stem + ".o"
        run("as", "-o", obj, source)
        objects.append(obj)
    run("ld", "-z", "noexecstack", "-Ttext-segment=0x10000000", "-o", "shared", *objects, *flags)
    for _ in range(5):
        output = subprocess.check_output([directory / "shared"], timeout=10)
        values = list(map(int, output.splitlines()))
        tids = {value >> 32 for value in values}
        if len(values) != 32 or len(tids) != 4 or 0 in tids:
            raise ValueError(f"Expected 32 tasks on four threads, got {len(values)} tasks on {tids}")
        for index, value in enumerate(values):
            expected = index
            for _ in range(32):
                expected = (expected * 3 + 1) & 0xFFFFFFFF
            if value & 0xFFFFFFFF != expected:
                raise ValueError(f"Corrupted result for task {index}")
    print("PASS std/fiber: 5 runs, 4 OS threads, 32 ZeroGo tasks, 32+ yields per task")


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--fincore", type=Path, default=ROOT.parent / "finc")
    args = parser.parse_args()
    with tempfile.TemporaryDirectory() as tmp:
        check(Path(tmp), args.fincore.resolve())
