#!/usr/bin/env bash
# Builds ../bsx_player.bin (the BS-X music player, 32 KiB) from player.s with
# ca65/ld65 (cc65). font.bin comes from font.py.
set -euo pipefail
cd "$(dirname "$0")"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
ca65 --cpu 65816 -o "$tmp/player.o" player.s
ld65 -C player.cfg -o ../bsx_player.bin "$tmp/player.o"
ls -l ../bsx_player.bin
