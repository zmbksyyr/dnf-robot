"""Reproducibly build the Windows deploy launcher with its manifest resource."""

import argparse
import os
from pathlib import Path
import shutil
import struct
import subprocess
import tempfile


ROOT = Path(__file__).resolve().parents[1]
SOURCE = ROOT / "tools/deploy-launcher"
RSRC_VERSION = "v0.10.2"


def _u16(data, offset):
    return struct.unpack_from("<H", data, offset)[0]


def _u32(data, offset):
    return struct.unpack_from("<I", data, offset)[0]


def manifest_resource(executable):
    """Return the PE resource directory tuple after confirming RT_MANIFEST exists."""
    data = Path(executable).read_bytes()
    if len(data) < 0x40 or data[:2] != b"MZ":
        raise ValueError("deploy launcher is not a PE executable")
    pe = _u32(data, 0x3C)
    if pe + 24 > len(data) or data[pe:pe + 4] != b"PE\0\0":
        raise ValueError("deploy launcher has an invalid PE header")
    sections = _u16(data, pe + 6)
    optional_size = _u16(data, pe + 20)
    optional = pe + 24
    magic = _u16(data, optional)
    if magic == 0x10B:
        directory_count_offset, directories = 92, 96
    elif magic == 0x20B:
        directory_count_offset, directories = 108, 112
    else:
        raise ValueError("deploy launcher has an unsupported PE optional header")
    if optional_size < directories + 24 or _u32(data, optional + directory_count_offset) <= 2:
        raise ValueError("deploy launcher has no PE resource directory")
    resource_rva = _u32(data, optional + directories + 16)
    resource_size = _u32(data, optional + directories + 20)
    if not resource_rva or not resource_size:
        raise ValueError("deploy launcher has an empty PE resource directory")

    section_table = optional + optional_size
    resource_offset = None
    for index in range(sections):
        section = section_table + index * 40
        if section + 40 > len(data):
            raise ValueError("deploy launcher has a truncated PE section table")
        virtual_size = _u32(data, section + 8)
        virtual_address = _u32(data, section + 12)
        raw_size = _u32(data, section + 16)
        raw_offset = _u32(data, section + 20)
        if virtual_address <= resource_rva < virtual_address + max(virtual_size, raw_size):
            resource_offset = raw_offset + resource_rva - virtual_address
            break
    if resource_offset is None or resource_offset + 16 > len(data):
        raise ValueError("deploy launcher resource directory is outside its PE sections")

    named = _u16(data, resource_offset + 12)
    ids = _u16(data, resource_offset + 14)
    entries = resource_offset + 16
    found = False
    for index in range(named + ids):
        entry = entries + index * 8
        if entry + 8 > len(data):
            raise ValueError("deploy launcher has a truncated resource table")
        name = _u32(data, entry)
        child = _u32(data, entry + 4)
        if not name & 0x80000000 and name & 0xFFFF == 24 and child & 0x80000000:
            found = True
            break
    if not found:
        raise ValueError("deploy launcher is missing its RT_MANIFEST resource")
    return resource_rva, resource_size


def build(output):
    output = Path(output).resolve()
    output.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(prefix="dnf-robot-launcher-") as temporary:
        work = Path(temporary) / "deploy-launcher"
        shutil.copytree(SOURCE, work, ignore=shutil.ignore_patterns("*.syso", "*.exe", "*.test"))
        env = dict(os.environ, GOOS="windows", GOARCH="amd64", CGO_ENABLED="0")
        subprocess.run(
            ["go", "run", f"github.com/akavel/rsrc@{RSRC_VERSION}",
             "-manifest", "app.manifest", "-o", "rsrc.syso"],
            cwd=work, env=env, check=True,
        )
        subprocess.run(
            ["go", "build", "-trimpath", "-ldflags=-s -w -H windowsgui", "-o", str(output), "."],
            cwd=work, env=env, check=True,
        )
    rva, size = manifest_resource(output)
    print(f"deploy launcher: {output} (manifest resource RVA=0x{rva:x}, bytes={size})")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=Path,
                        default=ROOT.parent / "x/dnf-robot/deploy-launcher.exe")
    parser.add_argument("--verify-only", type=Path,
                        help="verify RT_MANIFEST in an existing executable instead of building")
    args = parser.parse_args()
    if args.verify_only:
        rva, size = manifest_resource(args.verify_only)
        print(f"manifest resource: RVA=0x{rva:x}, bytes={size}")
        return
    build(args.output)


if __name__ == "__main__":
    main()
