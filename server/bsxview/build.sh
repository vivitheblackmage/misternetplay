#!/usr/bin/env bash
# Builds ../bsx_viewer.bin (the BS-X text viewer, 32 KiB) from viewer.s with
# ca65/ld65 (cc65). font.bin comes from font.py.
set -euo pipefail
cd "$(dirname "$0")"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
ca65 --cpu 65816 -o "$tmp/viewer.o" viewer.s
ld65 -C viewer.cfg -o ../bsx_viewer.bin "$tmp/viewer.o"
ls -l ../bsx_viewer.bin
