#!/usr/bin/env bash
# Builds ../bsx_reader.bin (the magazine reader, 32 KiB) from reader.s with
# ca65/ld65 (cc65). font.bin comes from font.py.
set -euo pipefail
cd "$(dirname "$0")"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
ca65 --cpu 65816 -o "$tmp/reader.o" reader.s
ld65 -C reader.cfg -o ../bsx_reader.bin "$tmp/reader.o"
ls -l ../bsx_reader.bin
