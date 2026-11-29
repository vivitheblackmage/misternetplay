#!/usr/bin/env bash
# Update test (ROADMAP 5e): older releases, then the new one, on a fake SD card.
# A card with a normal MiSTer setup (its own binary, cores, DOS shortcuts,
# MiSTer.ini) gets an old release the way its README said: the "SD card"
# folder copied (the player keeps their netplay.ini), then Scripts ->
# netplay_on, the old release's own script. Then the new kit is copied over it
# all, netplay.ini too (the careless way), and the new netplay_on runs.
#
# Checked after the update:
#   - MiSTer is the new MiSTer_online, MiSTer_offline the player's normal binary
#     (fetched again when an old netplay_on saved a netplay one there)
#   - the netplay cores on the card are exactly the new kit's: none left in
#     _Console, _Computer, _Netplay or older versions (shortcuts start those)
#   - DOS shortcuts in _Netplay/_DOS Games name a core that is there
#   - the player's netplay.ini (server=, key=, name=) and every file of their
#     own unchanged
#   - one reboot (none when that binary was active already); netplay_off brings the normal binary back, netplay_on again
#
#   tools/test_update.sh <new kit: netplay-kit.zip or its folder> [scenario ...]
#
# A scenario is "fresh" (no older release), or old releases joined with "+"
# installed one after another: a release zip (mister-netplay-vX.zip, its "SD
# card" folder) or a kit zip (netplay-kit.zip, the card's root). "offline:"
# before it: the MiSTer database cannot be reached. Without scenarios: fresh,
# each release in $NP_RELEASES (default releases/ of NP_BUILDS or this tree)
# alone, all of them in turn, v0.2+v0.4, and offline:v0.2+v0.4.
#
# Nothing outside a temporary folder is touched: the scripts get NP_FAT (old
# ones have /media/fat rewritten), reboot and sleep are stand-ins, and
# normal_main.py reads a local database (NP_DB_URL).
set -uo pipefail
export LC_ALL=C

here="$(cd "$(dirname "$0")/.." && pwd)"
new="${1:?usage: $0 <new kit zip or folder> [scenario ...]}"
shift
rel="${NP_RELEASES:-${NP_BUILDS:-$here}/releases}"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

# stand-ins: reboot is logged, sleep does nothing
mkdir -p "$work/bin"
printf '#!/bin/sh\necho reboot >> "$NP_TEST_LOG"\n' > "$work/bin/reboot"
printf '#!/bin/sh\n' > "$work/bin/sleep"
chmod +x "$work/bin/reboot" "$work/bin/sleep"
export PATH="$work/bin:$PATH" NP_TEST_LOG="$work/log"

# the player's normal binary, and a MiSTer database that has it
mkdir -p "$work/db"
{ printf '\177ELF official MiSTer binary\n'; seq 1 3000; } > "$work/db/MiSTer"
official="$work/db/MiSTer"
printf '{"files": {"MiSTer": {"url": "file://%s", "hash": "%s"}}}\n' "$official" "$(md5sum < "$official" | cut -c1-32)" > "$work/db/db.json"

any() {         # <path or unmatched glob> ...: one of them is there
	local f
	for f in "$@"; do [ -e "$f" ] && return 0; done
	return 1
}

unpack() {      # <zip or folder> <dir>: the card's root of a release or kit
	local src="$1" dir="$2" sd
	if [ -d "$src" ]; then cp -r "$src/." "$dir/"; return; fi
	mkdir -p "$dir.zip"
	python3 -I -c 'import sys, zipfile; zipfile.ZipFile(sys.argv[1]).extractall(sys.argv[2])' "$src" "$dir.zip" || return 1
	sd=$(find "$dir.zip" -maxdepth 2 -type d -name 'SD card' | head -n 1)
	cp -r "${sd:-$dir.zip}/." "$dir/"
	rm -rf "$dir.zip"
}

stock() {       # <card>: a MiSTer as a player has it before netplay
	local c="$1"
	mkdir -p "$c/_Console" "$c/_Computer" "$c/_Arcade/cores" "$c/_DOS Games" "$c/games/NES" "$c/games/AO486" "$c/Scripts" "$c/saves/NES"
	cp "$official" "$c/MiSTer"
	for f in _Console/NES_20250101.rbf _Console/SNES_20250101.rbf _Console/Gameboy_20250101.rbf _Console/GBA_20250101.rbf \
	         _Console/NeoGeo_20250101.rbf _Computer/ao486_20250101.rbf _Arcade/cores/jtbubl_20250101.rbf; do
		echo "the normal core $f" > "$c/$f"
	done
	echo '<misterromdescription><name>Bubble Bobble</name><rbf>jtbubl</rbf></misterromdescription>' > "$c/_Arcade/Bubble Bobble (US).mra"
	printf '<mistergamedescription>\n\t<rbf>_Computer/ao486</rbf>\n\t<file delay="1" type="s" index="2" path="../../games/AO486/doom.vhd"/>\n</mistergamedescription>\n' > "$c/_DOS Games/Doom.mgl"
	printf '[MiSTer]\nvideo_mode=8\n' > "$c/MiSTer.ini"
	echo 'a game' > "$c/games/NES/Kung Fu.nes"
	echo 'a save' > "$c/saves/NES/Kung Fu.sav"
	echo 'a disk' > "$c/games/AO486/doom.vhd"
	printf '#!/bin/bash\necho update_all\n' > "$c/Scripts/update_all.sh"
}

ini_mine() {    # <card>: the player's own settings in netplay.ini
	local i="$1/netplay.ini"
	[ -f "$i" ] || printf '[netplay]\nserver=\nkey=\nname=\n' > "$i"
	sed -i -e 's/^server=[^;]*/server=np.example.org:7845 /' -e 's/^key=[^;]*/key=k3y-of-mine /' -e 's/^name=[^;]*/name=Tester /' "$i"
	grep -q '^server=np.example.org' "$i" || printf 'server=np.example.org:7845\n' >> "$i"
	grep -q '^key=k3y-of-mine' "$i" || printf 'key=k3y-of-mine\n' >> "$i"
	grep -q '^name=Tester' "$i" || printf 'name=Tester\n' >> "$i"
}

old_install() { # <card> <release>: as its README said, with its own netplay_on
	local c="$1" r="$2" keep="" t="$work/old"
	rm -rf "$t" && mkdir -p "$t"
	unpack "$r" "$t" || { echo "  cannot read $r"; return 1; }
	[ -f "$c/netplay.ini" ] && keep="$work/ini.keep" && cp "$c/netplay.ini" "$keep"
	cp -r "$t/." "$c/"
	[ -n "$keep" ] && cp "$keep" "$c/netplay.ini"
	ini_mine "$c"
	# the old script, run where it would on the MiSTer
	sed "s|/media/fat|$c|g" "$c/Scripts/netplay_on.sh" > "$work/old_on.sh"
	(cd / && NP_FAT="$c" bash "$work/old_on.sh") > "$work/old_on.out" 2>&1
	if ! cmp -s "$c/MiSTer" "$t/MiSTer_online"; then
		echo "  (the old netplay_on of ${r##*/} did not switch: $(tail -n 1 "$work/old_on.out"))"
	fi
	# a release with ao486 in _Netplay: the player ran ao486_netplay_install,
	# which copied the DOS shortcuts with its core's name (needs root and loop
	# mounts, so only its result is made here)
	if [ -f "$c/Scripts/ao486_netplay_install.sh" ] && any "$c"/_Netplay/ao486_netplay*.rbf "$c"/_Netplay/_Cores/ao486_netplay*.rbf; then
		local core
		core=$(sed -nE 's/^NP_RBFS? = \[?"([^"]+)".*/\1/p' "$c/Scripts/ao486_netplay_install.sh" | head -n 1)
		mkdir -p "$c/_Netplay/_DOS Games"
		sed "s|<rbf>_Computer/ao486</rbf>|<rbf>$core</rbf>|" "$c/_DOS Games/Doom.mgl" > "$c/_Netplay/_DOS Games/Doom.mgl"
	fi
}

total=0 failed=0
scenario() {
	local name="$1" offline="" c="$work/card" k="$work/new" s bad=0
	total=$((total + 1))
	case "$name" in offline:*) offline=1; name="${name#offline:}" ;; esac
	echo "== ${offline:+offline: }$name"
	rm -rf "$c" "$k" && mkdir -p "$c" "$k"
	if [ -n "$offline" ]; then export NP_DB_URL="file://$work/db/none.json"; else export NP_DB_URL="file://$work/db/db.json"; fi
	stock "$c"
	(cd "$c" && find . -type f ! -path ./MiSTer -print0 | sort -z | xargs -0 md5sum) > "$work/stock.md5"
	if [ "$name" != fresh ]; then
		IFS=+ read -r -a olds <<< "$name"
		for s in "${olds[@]}"; do
			[ -e "$s" ] || s="$rel/$s/$(ls "$rel/$s" 2>/dev/null | grep -E '^(mister|nes)-netplay-.*\.zip$' | head -n 1)"
			old_install "$c" "$s" || { bad=1; break; }
		done
	fi
	local before_ini=""
	[ -f "$c/netplay.ini" ] && before_ini="$work/ini.before" && cp "$c/netplay.ini" "$before_ini"
	local had_mgl=""
	[ -f "$c/_Netplay/_DOS Games/Doom.mgl" ] && had_mgl=1
	local was_offline=""
	[ -f "$c/MiSTer_offline" ] && grep -q -F netplay.ini "$c/MiSTer_offline" && was_offline=netplay

	# the update: everything copied, then Scripts -> netplay_on
	unpack "$new" "$k" || { echo "  cannot read $new"; failed=$((failed + 1)); return; }
	cp -r "$k/." "$c/"
	local boots=1
	cmp -s "$c/MiSTer" "$k/MiSTer_online" && boots=0      # the same binary already: no restart
	: > "$work/log"
	(cd / && NP_FAT="$c" bash "$c/Scripts/netplay_on.sh") > "$work/on.out" 2>&1
	sed 's/^/  | /' "$work/on.out"

	ok()  { echo "  ok    $1"; }
	no()  { echo "  FAIL  $1"; bad=1; }
	cmp -s "$c/MiSTer" "$k/MiSTer_online" && ok "MiSTer is the new MiSTer_online" || no "MiSTer is not the new MiSTer_online"
	if [ -n "$offline" ] && [ -n "$was_offline" ]; then
		grep -q 'Not now' "$work/on.out" && ok "MiSTer_offline: the database out of reach, netplay_on said so and went on" || no "MiSTer_offline: no word of the database"
	elif cmp -s "$c/MiSTer_offline" "$official"; then
		ok "MiSTer_offline is the normal binary${was_offline:+ (fetched again: an old netplay_on had saved a netplay one)}"
	else
		no "MiSTer_offline is not the normal binary"
	fi
	[ "$(grep -c reboot "$work/log")" = $boots ] && ok "reboots: $boots$([ $boots = 0 ] && echo ' (the same binary was active)')" || no "reboots: $(grep -c reboot "$work/log"), not $boots"
	diff <(cd "$k" && find . -type f -iname '*netplay*.rbf' | sort) <(cd "$c" && find . -type f -iname '*netplay*.rbf' | sort) > "$work/cores.diff" \
		&& ok "the netplay cores are the new kit's, nothing else: $(cd "$c" && find . -type f -iname '*netplay*.rbf' | wc -l)" \
		|| { no "the netplay cores on the card differ from the kit's:"; sed 's/^/          /' "$work/cores.diff"; }
	local m dangling=0
	for m in "$c/_Netplay/_DOS Games"/*.mgl; do
		[ -f "$m" ] || continue
		local r
		r=$(sed -nE 's|.*<rbf>([^<]*)</rbf>.*|\1|p' "$m")
		any "$c/$r"_*.rbf "$c/$r.rbf" || { no "${m##*/} starts $r, which is not there"; dangling=1; }
	done
	if [ -n "$had_mgl" ]; then
		[ -f "$c/_Netplay/_DOS Games/Doom.mgl" ] && [ $dangling = 0 ] && ok "the DOS shortcut starts $(sed -nE 's|.*<rbf>([^<]*)</rbf>.*|\1|p' "$c/_Netplay/_DOS Games/Doom.mgl"), which is there" \
			|| { [ -f "$c/_Netplay/_DOS Games/Doom.mgl" ] || no "the DOS shortcut is gone"; }
	fi
	if [ -n "$before_ini" ]; then
		cmp -s "$c/netplay.ini" "$before_ini" && ok "netplay.ini is the player's own (server=, key=, name= kept)" || no "netplay.ini replaced: the player's server=, key=, name= are gone"
	else
		[ -f "$c/netplay.ini" ] && ok "netplay.ini made (there was none)" || no "no netplay.ini"
	fi
	(cd "$c" && md5sum -c --quiet "$work/stock.md5" > "$work/stock.out" 2>&1) && ok "the player's own files unchanged" || { no "the player's own files changed:"; sed 's/^/          /' "$work/stock.out"; }
	# files left from older releases that the new one has not (only noted)
	local left
	left=$(cd "$c" && find . -type f ! -path ./MiSTer ! -path ./MiSTer_offline ! -path ./netplay.ini ! -path './_Netplay/_DOS Games/*' | sed 's|^\./||' | sort \
		| comm -23 - <(cd "$k" && find . -type f | sed 's|^\./||' | sort) | comm -23 - <(sed -E 's/^[0-9a-f]+  \.\///' "$work/stock.md5" | sort) | tr '\n' ' ')
	[ -n "$left" ] && echo "  note  left from older releases: $left"

	# back to normal and on again
	: > "$work/log"
	(cd / && NP_FAT="$c" bash "$c/Scripts/netplay_off.sh") > "$work/off.out" 2>&1
	if [ -n "$offline" ] && [ -n "$was_offline" ]; then
		grep -q -F netplay.ini "$c/MiSTer" && ok "netplay_off without the database: refused, the netplay binary stays (no broken MiSTer)" || no "netplay_off without the database put a binary in place"
	else
		cmp -s "$c/MiSTer" "$official" && ok "netplay_off: the normal binary back" || { no "netplay_off: $(tail -n 1 "$work/off.out")"; }
		(cd / && NP_FAT="$c" bash "$c/Scripts/netplay_on.sh") > "$work/on2.out" 2>&1
		cmp -s "$c/MiSTer" "$k/MiSTer_online" && cmp -s "$c/MiSTer_offline" "$official" && [ "$(grep -c reboot "$work/log")" = 2 ] \
			&& ok "netplay_on again: the netplay binary, the normal one kept" || no "netplay_on again: $(tail -n 1 "$work/on2.out")"
	fi
	[ $bad = 0 ] || failed=$((failed + 1))
}

if [ $# -eq 0 ]; then
	all=""
	set -- fresh
	for v in $(ls "$rel" 2>/dev/null | grep -E '^v[0-9]' | sort -V); do
		set -- "$@" "$v"
		all="${all:+$all+}$v"
	done
	set -- "$@" "$all" v0.2+v0.4 offline:v0.2+v0.4
fi
for s in "$@"; do scenario "$s"; done
echo
if [ $failed = 0 ]; then echo "test_update: ALL PASS ($total)"; else echo "test_update: $failed of $total FAILED"; fi
[ $failed = 0 ]
