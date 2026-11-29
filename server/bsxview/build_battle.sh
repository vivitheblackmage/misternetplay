#!/usr/bin/env bash
# Builds ../bsx_battle.bin (the boss fight, 32 KiB) from battle.s with
# ca65/ld65; its pictures (art/*.bin) come from battle_art.py.
set -euo pipefail
cd "$(dirname "$0")"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
ca65 --cpu 65816 -o "$tmp/battle.o" battle.s
ld65 -C battle.cfg -o ../bsx_battle.bin "$tmp/battle.o"
ls -l ../bsx_battle.bin
