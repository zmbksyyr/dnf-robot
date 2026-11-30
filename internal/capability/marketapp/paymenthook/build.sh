#!/bin/sh
set -eu
# Usage: build.sh /absolute/path/to/temporary-build-directory
out=$1
mkdir -p "$out"
cd "$(dirname "$0")"
gcc -m32 -Os -fPIE -fvisibility=hidden -ffreestanding -fno-builtin -fno-stack-protector -fno-asynchronous-unwind-tables -fno-unwind-tables -c hook.c -o "$out/hook.o"
ld -m elf_i386 -T hook.ld "$out/hook.o" -o "$out/hook.elf"
objcopy -O binary -j .blob "$out/hook.elf" hook.bin
test -z "$(nm -u "$out/hook.elf")"
