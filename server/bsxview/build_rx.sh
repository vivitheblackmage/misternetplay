#!/usr/bin/env bash
# Builds ../bsx_rxtest.bin (the receiver test) from rxtest.s with ca65/ld65.
set -euo pipefail
cd "$(dirname "$0")"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
ca65 --cpu 65816 -o "$tmp/rxtest.o" rxtest.s
ld65 -C viewer.cfg -o ../bsx_rxtest.bin "$tmp/rxtest.o"
ls -l ../bsx_rxtest.bin
