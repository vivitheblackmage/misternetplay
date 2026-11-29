#!/usr/bin/env bash
# The BS-X BIOS in a headless Mesen (MesenCE) with a broadcast from the server:
# walks into Broadcast Station, downloads the first file of its list (the text
# viewer) and takes screenshots of the viewer and of B back to the town.
#
#   MESEN=<path to Mesen> BIOS=<BS-X BIOS> SERVER=<netplay-server binary> \
#   INI=<server ini whose bsx/town.json has building 2 with a news list> \
#   [PAK=<a .bs game: the memory pack, as on the MiSTer>] tools/bsx_mesen/run.sh OUTDIR
#
# Mesen runs with its own home in OUTDIR/home (a copy of the settings with Lua
# file access on), the broadcast is the server's -export-bsx. Look at OUTDIR/shot_*.png: the viewer
# by frame 4400, the town again after B (frame 4700). PRESS, SHOTS and END
# can be given to drive the viewer otherwise (drive.lua).
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
out="$(mkdir -p "$1" && cd "$1" && pwd)"
cfg="$out/home/.config/MesenCE"
mkdir -p "$cfg/Firmware" "$cfg/Satellaview" "$out/roms"
cp "$BIOS" "$cfg/Firmware/BS-X.bin"
cp "$BIOS" "$out/roms/bsx.sfc"
rom="$out/roms/bsx.sfc"
if [ -n "${PAK:-}" ]; then
	# a .bs game as the memory pack (as on the MiSTer), the BIOS from Firmware
	cp "$PAK" "$out/roms/pak.bs"
	rom="$out/roms/pak.bs"
fi
# Mesen's settings (MESEN_SETTINGS, default the user's MesenCE settings, for
# the controller in port 1), copied into this home with file access for the
# Lua script (screenshots) and RAM all zeros, so a run goes the same way
python3 -I - "${MESEN_SETTINGS:-$HOME/.config/MesenCE/settings.json}" "$cfg/settings.json" <<'PY'
import json, os, sys
s = json.load(open(sys.argv[1], encoding="utf-8-sig"))
s.setdefault("Debug", {}).setdefault("ScriptWindow", {}).update(AllowIoOsAccess=True, ScriptTimeout=100)
s.setdefault("Snes", {}).update(RamPowerOnState=os.environ.get("RAMSTATE", "AllZeros"), EnableRandomPowerOnState=False, BsxUseCustomTime=False)
json.dump(s, open(sys.argv[2], "w"))
PY
rm -rf "$cfg/Saves"
rm -rf "$out/sat" "$cfg/Satellaview"/*
"$SERVER" -config "$INI" -export-bsx "$out/sat"
cp "$out/sat"/* "$cfg/Satellaview/"
cd "$out"
HOME="$out/home" BSXM_DIR="$here" OUT="$out/shot" \
	MASH="${MASH:-780-2400/30:start+a 2700-3300/60:a 3900-4300/45:a}" \
	PRESS="${PRESS:-2420:start 2450:a 4500-4506:right 4700-4706:b}" \
	WALK="3000:240,200;240,310;166,310;166,280" AFTER="up a a" \
	SHOTS="${SHOTS:-4400 4540 4760 5000}" END="${END:-5000}" \
	timeout 300 "$MESEN" --testRunner "$here/main.lua" "$rom" 2>&1 | { grep -v "Uninitialized memory" || true; } | tail -"${TAIL:-3}"
ls "$out"/shot_*.png
