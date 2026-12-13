"""Run selected example functions verbatim from the pinned Go source archive."""

import json
import re
import subprocess
import tarfile
import tempfile
from pathlib import Path

import pack_std


EXAMPLES = {
    "bufio": ["Scanner_words"],
    "bytes": ["Buffer_Cap", "Buffer_Grow", "Buffer_Len", "Buffer_Next", "Buffer_Read", "Buffer_ReadByte"],
    "container/list": [""],
    "container/ring": ["Ring_Do"],
    "context": ["WithValue"],
    "crypto/sha256": ["Sum256"],
    "encoding/base32": ["Encoding_EncodeToString", "Encoding_DecodeString"],
    "encoding/base64": ["Encoding_EncodeToString", "Encoding_DecodeString"],
    "encoding/binary": ["Write", "Write_multi", "Read", "Read_multi", "ByteOrder_put", "ByteOrder_get", "PutUvarint", "PutVarint", "Uvarint", "Varint"],
    "encoding/csv": ["Reader", "Reader_ReadAll", "Writer", "Writer_WriteAll"],
    "encoding/hex": ["EncodeToString", "DecodeString", "Encode", "Decode", "Dump"],
    "encoding/json": ["Marshal", "Unmarshal"],
    "fmt": ["Errorf", "Fscanf", "Fscanln", "Sscanf", "Print", "Println", "Printf", "Sprint", "Sprintln", "Sprintf", "Fprint", "Fprintln", "Fprintf"],
    "html": ["EscapeString", "UnescapeString"],
    "maps": ["Clone", "Copy", "DeleteFunc", "Equal"],
    "math/big": ["Int_SetString", "Int_Scan", "Rat_SetString", "Rat_Scan"],
    "math/cmplx": ["Abs", "Exp", "Polar"],
    "net": ["IPv4", "ParseCIDR", "ParseIP", "IP_DefaultMask", "IP_Equal", "IP_IsLoopback", "IP_IsPrivate", "IP_Mask", "IP_String", "CIDRMask", "IPv4Mask"],
    "net/url": ["Values"],
    "os": ["Expand", "ExpandEnv", "LookupEnv", "Getenv"],
    "path": ["Base", "Clean", "Dir", "Ext", "Join", "Match"],
    "path/filepath": ["Ext"],
    "regexp": ["MatchString", "QuoteMeta", "Regexp_FindString", "Regexp_FindStringIndex", "Regexp_FindStringSubmatch", "Regexp_FindAllString", "Regexp_FindAllStringSubmatch", "Regexp_FindAllStringSubmatchIndex", "Regexp_ReplaceAllString", "Regexp_Split"],
    "slices": ["BinarySearch", "Compact", "Contains", "Equal", "Reverse", "Sort"],
    "sort": ["IntsAreSorted"],
    "strconv": ["FormatFloat", "ParseFloat"],
    "strings": ["Builder", "Compare", "NewReplacer", "Index", "LastIndex", "EqualFold", "TrimSpace"],
    "sync": ["Once", "OnceValue"],
    "time": ["Duration_String", "Duration_Round", "Duration_Truncate", "ParseDuration", "Time_Add", "Time_Sub", "Time_Date", "FixedZone"],
    "unicode": ["IsLetter", "IsDigit"],
}


def check_example(package, name, source, directory):
    function = "Example" + name
    match = re.search(rf"^func {function}\(\) \{{.*?^\}}$", source, re.M | re.S)
    if not match:
        raise ValueError(f"Missing {package}.{function}")
    body = match.group()
    expected = body.split("// Output:", 1)[1].rsplit("}", 1)[0]
    expected = re.sub(r"^\s*// ?", "", expected, flags=re.M).strip()
    program = directory / "main.go"
    binary = directory / "example"
    imports = ['"fmt"']
    if f'"{package}"' not in imports:
        imports.append(f'"{package}"')
    for extra in ("bytes", "cmp", "encoding/hex", "errors", "io", "log", "math", "os", "slices", "sort", "strconv", "strings", "time"):
        alias = extra.split("/")[-1]
        if f"{alias}." in body and extra != package and f'"{extra}"' not in imports:
            imports.append(f'"{extra}"')
    program.write_text(
        f'package main\nimport ({"; ".join(imports)})\n{body}\nfunc main() {{ {function}() }}\n'
    )
    subprocess.run([Path(pack_std.ROOT) / "bin/zerogo", "build", "-o", binary, program], check=True)
    output = subprocess.check_output([binary], text=True, timeout=10).strip()
    if output != expected:
        raise ValueError(f"{package}.{function}: expected {expected!r}, got {output!r}")
    print(f"PASS {package}.{function}")


def main():
    config = json.loads(Path(pack_std.CONFIG_PATH).read_text())
    archive = pack_std.ensure_go_tarball(config)
    with tarfile.open(archive, "r:gz") as sources, tempfile.TemporaryDirectory() as directory:
        for package, names in EXAMPLES.items():
            source = sources.extractfile(f"go/src/{package}/example_test.go").read().decode()
            for name in names:
                check_example(package, name, source, Path(directory))


if __name__ == "__main__":
    main()
