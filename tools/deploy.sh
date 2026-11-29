#!/usr/bin/env bash
# Copy the netplay builds to a MiSTer over SSH (default password: 1).
#
#   tools/deploy.sh <mister-ip> [core|main|ini|arcade|all] [--no-reboot]
#
#   core  NES_MiSTer/output_files/NES.rbf  -> /media/fat/_Netplay/_Cores/NES_netplay_<build date>.rbf
#         SNES_MiSTer/output_files/SNES.rbf -> /media/fat/_Netplay/_Cores/SNES_netplay_<build date>.rbf
#         Gameboy2P_MiSTer/output_files/Gameboy.rbf -> .../_Cores/GAMEBOY2P_netplay_<build date>.rbf
#         GBA_MiSTer/output_files/GBA.rbf -> .../_Cores/GBA_netplay_<build date>.rbf (wireless adapter, SPEC.md 13)
#         NeoGeo, ao486 the same (SPEC.md 1.1); an old copy in _Console,
#         _Computer, _Netplay or _Cores is removed (game shortcuts would start
#         one in _Console instead of the normal core)
#         (each when built)
#   main  Main_MiSTer/bin/MiSTer           -> /media/fat/MiSTer_online, plus
#         Scripts/netplay_on.sh and netplay_off.sh to switch (your MiSTer is kept)
#   arcade jtcores/release/mister/jtbubl.rbf -> /media/fat/_Arcade/cores/jtbubl-netplay.rbf
#         and "Bubble Bobble (US, Ver 5.1) [netplay].mra" made on the MiSTer from
#         its own US Ver 5.1 MRA with <rbf>jtbubl-netplay</rbf> and the DIP switch
#         Language on English by default (bit 0; the MRA's default ff is Japanese). Jotego's jtbubl.rbf and its MRAs
#         are not touched (Main picks <rbf>jtbubl</rbf> by "jtbubl" + "." or "_",
#         so the "-" keeps the netplay core out of the normal MRAs).
#   ini   tools/netplay.ini.example        -> /media/fat/netplay.ini (only if missing)
#
# A new MiSTer binary only takes effect after a reboot. The script reboots only
# when the netplay binary is the active one (and not with --no-reboot).
set -euo pipefail

# ssh/scp ask for the MiSTer's password (default 1). Without a terminal (from a
# script), tools/sshpw.py types it when it is there; MISTER_PW, default 1.
if [ -z "${SSHPW_WRAPPED:-}" ] && [ ! -t 0 ] && [ -f "$(dirname "$0")/sshpw.py" ]; then
	export SSHPW_WRAPPED=1 SSHPW="${MISTER_PW:-1}"
	exec python3 -I "$(dirname "$0")/sshpw.py" "$0" "$@"
fi

host="${1:?usage: deploy.sh <mister-ip> [core|main|ini|arcade|all] [--no-reboot]}"
what="${2:-all}"
reboot=1
[ "${3:-}" = "--no-reboot" ] && reboot=0

root="$(cd "$(dirname "$0")/.." && pwd)"
ssh_opts=(-o StrictHostKeyChecking=accept-new)

if [[ "$what" == core || "$what" == all ]]; then
	n=0
	ssh "${ssh_opts[@]}" "root@$host" 'mkdir -p /media/fat/_Netplay/_Cores'
	for c in NES:NES_MiSTer/output_files/NES.rbf SNES:SNES_MiSTer/output_files/SNES.rbf \
	         GAMEBOY2P:Gameboy2P_MiSTer/output_files/Gameboy.rbf GBA:GBA_MiSTer/output_files/GBA.rbf \
	         NeoGeo:NeoGeo_MiSTer/output_files/NeoGeo.rbf ao486:ao486_MiSTer/output_files/ao486.rbf; do
		rbf="$root/${c#*:}"
		[ -f "$rbf" ] || continue
		name="${c%%:*}_netplay_$(date -r "$rbf" +%Y%m%d).rbf"
		ssh "${ssh_opts[@]}" "root@$host" "cd /media/fat && rm -f _Console/${c%%:*}_netplay*.rbf _Computer/${c%%:*}_netplay*.rbf _Netplay/${c%%:*}_netplay*.rbf _Netplay/_Cores/${c%%:*}_netplay*.rbf"
		scp "${ssh_opts[@]}" "$rbf" "root@$host:/media/fat/_Netplay/_Cores/$name"
		echo "core -> /media/fat/_Netplay/_Cores/$name"
		n=$((n + 1))
	done
	[ $n -gt 0 ] || { echo "no core built - build one in Quartus first"; exit 1; }
fi

if [[ "$what" == arcade ]]; then
	rbf="$root/jtcores/release/mister/jtbubl.rbf"
	[ -f "$rbf" ] || { echo "no $rbf - run tools/jt_build.sh bubl first"; exit 1; }
	ssh "${ssh_opts[@]}" "root@$host" 'rm -f /media/fat/_Arcade/cores/jtbubl-netplay*.rbf'
	scp "${ssh_opts[@]}" "$rbf" "root@$host:/media/fat/_Arcade/cores/jtbubl-netplay_$(date -r "$rbf" +%Y%m%d).rbf"
	ssh "${ssh_opts[@]}" "root@$host" 'cd /media/fat/_Arcade && src="_alternatives/_Bubble Bobble/Bubble Bobble (US, Ver 5.1).mra" &&
		{ [ -f "$src" ] || { echo "no $src on the MiSTer (update_all installs it)"; exit 1; }; } &&
		sed -e "s|<rbf>jtbubl</rbf>|<rbf>jtbubl-netplay</rbf>|" -e "s|</name>| [netplay]</name>|" -e "/<switches /s|default=\"ff,ff\"|default=\"fe,ff\"|" "$src" > "Bubble Bobble (US, Ver 5.1) [netplay].mra" &&
		rm -f "Bubble Bobble (Japan, Ver 0.1) [netplay].mra"'
	echo "arcade -> /media/fat/_Arcade/cores/jtbubl-netplay.rbf, _Arcade/Bubble Bobble (US, Ver 5.1) [netplay].mra"
fi

if [[ "$what" == main || "$what" == all ]]; then
	bin="$root/Main_MiSTer/bin/MiSTer"
	[ -f "$bin" ] || { echo "no $bin - run make in Main_MiSTer first"; exit 1; }
	# /media/fat/MiSTer (the binary that boots) is left alone, unless the
	# netplay binary is the active one: then it is updated too.
	ssh "${ssh_opts[@]}" "root@$host" 'mkdir -p /media/fat/Scripts'
	scp "${ssh_opts[@]}" "$bin" "root@$host:/media/fat/MiSTer_online.new"
	scp "${ssh_opts[@]}" "$root"/tools/mister-scripts/netplay_{on,off}.sh "root@$host:/media/fat/Scripts/"
	ssh "${ssh_opts[@]}" "root@$host" 'mkdir -p /media/fat/Scripts/.config/netplay'
	scp "${ssh_opts[@]}" "$root"/tools/mister-scripts/normal_main.py "root@$host:/media/fat/Scripts/.config/netplay/"
	active=$(ssh "${ssh_opts[@]}" "root@$host" 'cd /media/fat && chmod +x MiSTer_online.new Scripts/netplay_on.sh Scripts/netplay_off.sh &&
		if [ -f MiSTer_online ] && cmp -s MiSTer MiSTer_online; then
			cp MiSTer_online.new MiSTer.new && mv MiSTer.new MiSTer && echo yes
		else echo no; fi
		mv MiSTer_online.new MiSTer_online')
	echo "main -> /media/fat/MiSTer_online, scripts -> /media/fat/Scripts/netplay_on.sh, netplay_off.sh"
	if [ "$active" = yes ]; then
		echo "netplay binary was active: /media/fat/MiSTer updated too"
	else
		echo "your normal /media/fat/MiSTer is untouched; run netplay_on from the Scripts menu to switch"
		reboot=0
	fi
fi

if [[ "$what" == ini || "$what" == all ]]; then
	ssh "${ssh_opts[@]}" "root@$host" '[ -f /media/fat/netplay.ini ]' \
		&& echo "netplay.ini already on the MiSTer, not touched" \
		|| { scp "${ssh_opts[@]}" "$root/tools/netplay.ini.example" "root@$host:/media/fat/netplay.ini"; echo "ini -> /media/fat/netplay.ini"; }
fi

if [[ ( "$what" == main || "$what" == all ) && $reboot == 1 ]]; then
	echo "rebooting $host"
	ssh "${ssh_opts[@]}" "root@$host" 'sync; reboot' || true
fi
