#!/usr/bin/env bash
# Collects a release in releases/<version>/ and tags the source it came from.
#
#   tools/make_release.sh v0.2
#
# Checks first that everything is committed and that the builds are newer than
# the sources: the cores (.rbf; Quartus is not re-run, tools/quartus_build.sh),
# Main_MiSTer (rebuilt here, it is quick) and the server (server/build.sh when
# Docker runs, else the existing builds must be newer than the Go files).
# The binaries stay out of git (releases/ is ignored); the tag <version> in this
# repo and in NES_MiSTer, SNES_MiSTer, Gameboy2P_MiSTer, GBA_MiSTer, NeoGeo_MiSTer, ao486_MiSTer, jtcores and Main_MiSTer marks their source.
# The ao486 DOS kit floppy (NETPLAY.IMG) is built here (Open Watcom in Docker).
# The updates (SPEC.md 1.2 and 7, Updates): releases/<version>/github/ holds
# every file to attach to the GitHub release (tools/make_update_assets.py):
# downloader's database, the SD card files, the servers and their signed
# manifest. The signing key (NETPLAY_SIGN_KEY, ed25519 PEM) stays on this
# computer; the servers get its public half and the repository (NETPLAY_REPO).
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
ver="${1:-}"
[[ "$ver" =~ ^v[0-9]+(\.[0-9]+)*(-[A-Za-z0-9.]+)?$ ]] || { echo "usage: $0 v<major>.<minor>  (e.g. v0.2)"; exit 1; }
out="$root/releases/$ver"
[ -e "$out" ] && { echo "$out exists already"; exit 1; }
cd "$root"

fail() { echo "not released: $*"; exit 1; }

repo="${NETPLAY_REPO:-vivitheblackmage/misternetplay}"
signkey="${NETPLAY_SIGN_KEY:-$HOME/.config/netplay/update-signing.pem}"
[ -f "$signkey" ] || fail "no update signing key at $signkey (NETPLAY_SIGN_KEY; openssl genpkey -algorithm ed25519)"
updkey=$(openssl pkey -in "$signkey" -pubout -outform DER 2>/dev/null | tail -c 32 | base64) || true
[ "${#updkey}" = 44 ] || fail "$signkey is not an ed25519 private key"

# SOURCE.txt: where the binaries come from (the public repo's tag, the upstreams)
write_source() {
	{
		echo "NES, SNES, Game Boy 2P, GBA wireless, Neo Geo, arcade and ao486 netplay $ver, $(date '+%Y-%m-%d')"
		echo
		echo "Source code: https://github.com/$repo, tag $ver"
		echo "  NES core:    github.com/MiSTer-devel/NES_MiSTer  $(sed -n 's/^NES_BASE=\(.......\).*/\1/p' setup.sh) + patches/NES_MiSTer ($(ls patches/NES_MiSTer/*.patch | wc -l) patches)"
		echo "  SNES core:   github.com/MiSTer-devel/SNES_MiSTer $(sed -n 's/^SNES_BASE=\(.......\).*/\1/p' setup.sh) + patches/SNES_MiSTer ($(ls patches/SNES_MiSTer/*.patch | wc -l) patches)"
		echo "  Game Boy 2P: github.com/pomstazlesa/Gameboy2PUW_MiSTer $(sed -n 's/^GB2P_BASE=\(.......\).*/\1/p' setup.sh) + patches/Gameboy2P_MiSTer ($(ls patches/Gameboy2P_MiSTer/*.patch | wc -l) patches)"
		echo "  GBA:         github.com/MiSTer-devel/GBA_MiSTer  $(sed -n 's/^GBA_BASE=\(.......\).*/\1/p' setup.sh) + patches/GBA_MiSTer ($(ls patches/GBA_MiSTer/*.patch | wc -l) patches)"
		echo "  Neo Geo:     github.com/MiSTer-devel/NeoGeo_MiSTer $(sed -n 's/^NEOGEO_BASE=\(.......\).*/\1/p' setup.sh) + patches/NeoGeo_MiSTer ($(ls patches/NeoGeo_MiSTer/*.patch | wc -l) patches)"
		echo "  ao486 (PC):  github.com/MiSTer-devel/ao486_MiSTer $(sed -n 's/^AO486_BASE=\(.......\).*/\1/p' setup.sh) + patches/ao486_MiSTer ($(ls patches/ao486_MiSTer/*.patch | wc -l) patches; the NE2000 card from ao486_MiSTer PR #238 by georgemog, its core from apolkosnik's Minimig-AGA_MiSTer)"
		echo "  Arcade:      github.com/jotego/jtcores        $(sed -n 's/^JTCORES_BASE=\(.......\).*/\1/p' setup.sh) + patches/jtcores ($(ls patches/jtcores/*.patch | wc -l) patches)"
		echo "  Main binary: github.com/MiSTer-devel/Main_MiSTer $(sed -n 's/^MAIN_BASE=\(.......\).*/\1/p' setup.sh) + patches/Main_MiSTer ($(ls patches/Main_MiSTer/*.patch | wc -l) patches)"
		echo "  Server, tools, NetPong, the ao486 DOS kit (games/AO486/NETPLAY.IMG): in the repository"
		echo "  itself (tools/ao486/dos: NPMENU and NPIPX are ours, GPL-2.0-or-later; NE2000.COM is"
		echo "  the Crynwr packet driver, GPL-1.0, its source in tools/ao486/dos/crynwr)."
		echo
		echo "./setup.sh at that tag recreates the source trees. Licence GPL-3.0."
	} > "$1"
}
clean() {   # $1 repo dir; the miniz ChangeLog shows as modified from line endings and is ignored
	local d
	d=$(git -C "$1" status --porcelain --untracked-files=no | grep -v ' lib/miniz/ChangeLog.md$' || true)
	[ -z "$d" ] || fail "$1 has uncommitted changes:"$'\n'"$d"
}
clean .
clean NES_MiSTer
clean SNES_MiSTer
clean Gameboy2P_MiSTer
clean GBA_MiSTer
clean NeoGeo_MiSTer
clean ao486_MiSTer
clean jtcores
clean Main_MiSTer
for r in . NES_MiSTer SNES_MiSTer Gameboy2P_MiSTer GBA_MiSTer NeoGeo_MiSTer ao486_MiSTer jtcores Main_MiSTer; do
	git -C "$r" rev-parse -q --verify "refs/tags/$ver" >/dev/null && fail "tag $ver exists in $r"
done

# patches/ must be what the repos' netplay branches hold
for r in NES_MiSTer SNES_MiSTer Gameboy2P_MiSTer GBA_MiSTer NeoGeo_MiSTer ao486_MiSTer jtcores Main_MiSTer; do
	case $r in NES_MiSTer) var=NES_BASE;; SNES_MiSTer) var=SNES_BASE;; Gameboy2P_MiSTer) var=GB2P_BASE;; GBA_MiSTer) var=GBA_BASE;; NeoGeo_MiSTer) var=NEOGEO_BASE;; ao486_MiSTer) var=AO486_BASE;; jtcores) var=JTCORES_BASE;; *) var=MAIN_BASE;; esac
	base=$(sed -n "s/^$var=\(.*\)/\1/p" setup.sh)
	n_repo=$(git -C "$r" rev-list --count "$base..HEAD")
	n_patch=$(ls patches/"$r"/*.patch | wc -l)
	[ "$n_repo" = "$n_patch" ] || fail "$r has $n_repo commits on $base but patches/$r has $n_patch (export with git format-patch)"
done

# core: the .rbf must be newer than every tracked source file (not the ones
# Quartus itself rewrites at the end of a build: .qsf, .cdf, pin dump)
for core in NES SNES Gameboy2P GBA NeoGeo ao486; do
	case $core in Gameboy2P) rbf=Gameboy2P_MiSTer/output_files/Gameboy.rbf;; *) rbf=${core}_MiSTer/output_files/$core.rbf;; esac
	[ -f "$rbf" ] || fail "no $rbf (CORE=$core tools/quartus_build.sh)"
	newest=$(cd ${core}_MiSTer && git ls-files -z -- . ':!*.md' ':!sim/*' ':!npsim/*' ':!*.qsf' ':!*.cdf' ':!*pin_model_dump.txt' | xargs -0 stat -c '%Y %n' | sort -n | tail -1)
	[ "${newest%% *}" -le "$(stat -c %Y "$rbf")" ] || fail "$rbf is older than ${newest#* } (rebuild with CORE=$core tools/quartus_build.sh)"
done

# arcade: tools/jt_build.sh builds only committed jtcores and puts the commit in
# the core's version (OSD string): it must be jtcores' HEAD
arbf=jtcores/release/mister/jtbubl.rbf
[ -f "$arbf" ] || fail "no $arbf (tools/jt_build.sh bubl)"
aver=$(python3 -I -c 'import sys, re; b=bytes(int(x,16) for x in open(sys.argv[1]).read().split()).decode("latin1"); m=re.search(r";V,v([0-9a-f]+)", b); print(m.group(1) if m else "")' jtcores/cores/bubl/mister/cfgstr.hex)
[ "$aver" = "$(git -C jtcores rev-parse --short=7 HEAD)" ] || fail "$arbf is version '$aver', jtcores is at $(git -C jtcores rev-parse --short=7 HEAD) (tools/jt_build.sh bubl)"
[ "$arbf" -nt jtcores/cores/bubl/mister/cfgstr.hex ] || fail "$arbf is older than its OSD string (tools/jt_build.sh bubl)"

# Main_MiSTer: rebuild (incremental), with the release's version (its file
# built again: make does not see a changed define)
rm -f Main_MiSTer/bin/support/netplay/version_note.cpp.o
(cd Main_MiSTer && set +u && source setup_default_toolchain.sh >/dev/null && make -j8 NETPLAY_VERSION="$ver" >/dev/null) || fail "Main_MiSTer build"
LC_ALL=C grep -aq "^$ver\$" <(strings Main_MiSTer/bin/MiSTer) || fail "Main_MiSTer/bin/MiSTer does not carry $ver"

# server
# the server: its version and "release" (version.go); without Docker the
# builds there must already be the release's
if docker info >/dev/null 2>&1; then NETPLAY_VERSION="$ver" NETPLAY_RELEASE=1 NETPLAY_REPO="$repo" NETPLAY_UPDATE_KEY="$updkey" server/build.sh >/dev/null || fail "server build"; fi
[ "$(server/build/netplay-server-linux-amd64 -version)" = "netplay-server $ver release" ] || fail "server/build is not the $ver release build (server/build.sh with NETPLAY_VERSION=$ver NETPLAY_RELEASE=1)"
for f in server/build/netplay-server.exe server/build/netplay-server-linux-*; do
	LC_ALL=C grep -aqF "$updkey" "$f" && LC_ALL=C grep -aqF "$repo" "$f" || fail "$f does not have the update key and $repo (server/build.sh with NETPLAY_REPO and NETPLAY_UPDATE_KEY)"
done
for f in netplay-server.exe netplay-server-linux-amd64 netplay-server-linux-arm64 netplay-server-linux-armv7 install-linux.sh make-magazine.bat; do
	[ -f "server/build/$f" ] || fail "no server/build/$f (server/build.sh, needs Docker)"
	for g in server/*.go server/radio_conv.wasm server/install-linux.sh; do
		[ "server/build/$f" -nt "$g" ] || fail "server/build/$f is older than $g (server/build.sh, needs Docker)"
	done
done

# the ao486 DOS kit floppy, from the committed sources (make_kit.sh takes it)
tools/ao486/dos/netplay/build.sh dist/ao486-dos >/dev/null 2>&1 || fail "ao486 DOS kit build (tools/ao486/dos/netplay/build.sh, needs Docker)"

# --keep-ini: the kit has netplay.ini.example, so copying it never replaces a
# player's netplay.ini (netplay_on makes one from it when there is none)
tools/make_kit.sh --keep-ini --updates "$repo" >/dev/null

mkdir -p "$out/server"
# the cores as on the SD card: _Netplay/_Cores, with their build date (SPEC.md 1.1)
d() { date -r "$1" +%Y%m%d; }
mkdir -p "$out/_Netplay/_Cores"
cp NES_MiSTer/output_files/NES.rbf "$out/_Netplay/_Cores/NES_netplay_$(d NES_MiSTer/output_files/NES.rbf).rbf"
cp SNES_MiSTer/output_files/SNES.rbf "$out/_Netplay/_Cores/SNES_netplay_$(d SNES_MiSTer/output_files/SNES.rbf).rbf"
cp Gameboy2P_MiSTer/output_files/Gameboy.rbf "$out/_Netplay/_Cores/GAMEBOY2P_netplay_$(d Gameboy2P_MiSTer/output_files/Gameboy.rbf).rbf"
cp GBA_MiSTer/output_files/GBA.rbf "$out/_Netplay/_Cores/GBA_netplay_$(d GBA_MiSTer/output_files/GBA.rbf).rbf"
cp NeoGeo_MiSTer/output_files/NeoGeo.rbf "$out/_Netplay/_Cores/NeoGeo_netplay_$(d NeoGeo_MiSTer/output_files/NeoGeo.rbf).rbf"
cp ao486_MiSTer/output_files/ao486.rbf "$out/_Netplay/_Cores/ao486_netplay_$(d ao486_MiSTer/output_files/ao486.rbf).rbf"
mkdir -p "$out/ao486"
cp dist/ao486-dos/NETPLAY.IMG "$out/ao486/"
cp tools/mister-scripts/ao486_netplay_install.sh tools/mister-scripts/ao486_netplay_uninstall.sh "$out/ao486/"
mkdir -p "$out/arcade"
cp "$arbf" "$out/arcade/jtbubl-netplay_$(d "$arbf").rbf"
cp tools/arcade/*.mra "$out/arcade/"
cp Main_MiSTer/bin/MiSTer "$out/MiSTer_online"
cp dist/netplay-kit.zip "$out/"
cp server/build/netplay-server* server/build/install-linux.sh server/build/make-magazine.bat server/README.md server/THIRD-PARTY.txt "$out/server/"
chmod +x "$out/MiSTer_online" "$out"/server/netplay-server-linux-* "$out/server/install-linux.sh"
write_source "$out/SOURCE.txt"
cp RELEASE_NOTES.md "$out/"
tools/make_bundle.sh "$out" >/dev/null       # mister-netplay-<version>.zip: everything ready in one file
# what the GitHub release gets, nothing more: the updates' files, the zip
# with everything, and (below) md5sums.txt
python3 -I tools/make_update_assets.py --kit "$out/netplay-kit.zip" --server "$out/server" --version "$ver" --repo "$repo" \
	--timestamp "$(git log -1 --format=%ct)" --key "$signkey" --out "$out/github" >/dev/null || fail "the update files (tools/make_update_assets.py)"
cp "$out/mister-netplay-$ver.zip" "$out/github/"
(cd "$out" && find . -type f ! -name md5sums.txt | sort | xargs -d '\n' md5sum > md5sums.txt)
cp "$out/md5sums.txt" "$out/github/"

# Nothing private may be in a release (names, addresses, paths, e-mail)
if [ -x tools/check_private.sh ]; then
	tools/check_private.sh "$out" || { rm -rf "$out"; fail "private data in the release (see above)"; }
fi

for r in . NES_MiSTer SNES_MiSTer Gameboy2P_MiSTer GBA_MiSTer NeoGeo_MiSTer ao486_MiSTer jtcores Main_MiSTer; do git -C "$r" tag -a "$ver" -m "NES, SNES, Game Boy 2P, GBA wireless, Neo Geo, arcade and ao486 netplay $ver"; done
echo "releases/$ver:"
(cd "$out" && find . -type f | sort | sed 's|^\./|  |')
echo "Tagged $ver in this repo, NES_MiSTer, SNES_MiSTer, Gameboy2P_MiSTer, GBA_MiSTer, NeoGeo_MiSTer, ao486_MiSTer, jtcores and Main_MiSTer."
