# netplay-server

A private lobby and relay for NES netplay on MiSTer. One small file, no
dependencies:

| File | Computer |
| --- | --- |
| `netplay-server.exe` | Windows |
| `netplay-server-linux-amd64` | Linux PC/NAS (x86-64) |
| `netplay-server-linux-arm64` | Raspberry Pi 3/4/5 with 64-bit Raspberry Pi OS |
| `netplay-server-linux-armv7` | Raspberry Pi with a 32-bit OS, MiSTer |

Build with `./build.sh` (Go in Docker). Everything ends up in `build/`.

## How it works

A player picks **Netplay → Host** in the OSD and loads a game: a room opens on
the server. For everyone else the room shows up in the file browser as the
folder `_Netplay/Rooms/<name> - <game>/`; whoever loads the game in it joins.
The MiSTers then try to talk to each other directly (hole punching); when that
does not work, the server passes the traffic on. The players never need to
open a port.

## Start on Windows

Double-click `netplay-server.exe`. The first start creates `netplay-server.ini`
next to it, with a random key.

## Start on Linux / Raspberry Pi (starts at boot)

Copy the whole `build/` folder to the Pi (for example
`scp -r build pi@raspberrypi.local:netplay-server`), and there:

```sh
cd netplay-server
sudo sh install-linux.sh
```

The script picks the right file for the computer, installs it in
`/opt/netplay-server`, starts the server as a service (own user `netplay`) and
prints the key and what goes into the MiSTer's `netplay.ini`. To update: run the
same command with new files. To remove: `sudo sh install-linux.sh remove`. A
`bsx/` (the Satellaview town) and `data/` (the members and the history) next to
the script are copied over only when `/opt/netplay-server` has none yet.
Log: `journalctl -u netplay-server -f`. Games to hand out: `/opt/netplay-server/roms`.

Without systemd, or just to try it: run `./netplay-server-linux-arm64` directly.

## Settings (`netplay-server.ini`)

```ini
port=7845          ; UDP + TCP
key=3f9c...        ; the same key in the players' netplay.ini
roms=roms          ; games the server hands out (in RAM only on the MiSTers):
                   ; roms/NES (or roms itself), roms/SNES and roms/GB
catalog=catalog.txt ; "md5 name" per line: versions everyone brings themselves
public_page=yes    ; the status page needs no key (anyone can see rooms, player names and
                   ; the game list); no = it needs ?key= too. Joining and downloading
                   ; always need the key.
; what the server does besides netplay, each on or off:
games=on           ; hand out the games in the roms folder
scores=on          ; high scores read from the games' RAM
history=on         ; keep who played what with whom, and the scores (in data/)
history_months=12  ; how long the matches' details are kept
members=on         ; member cards: each MiSTer logs in with its own key; a member's
                   ; name is theirs alone (required: only members play)
bsx=off            ; Satellaview: a BS-X town (news, articles, polls, radio, a boss)
bsx_welcome=Welcome to the netplay server!  ; the town's welcome text
bsx_hold=15        ; minutes the town's new texts wait (see below)
updates=on         ; the admin page's Updates: new releases, Install (see below)
```

Netplay (the rooms and the relay) is the server; everything else is a feature
you turn on or off, here or on the admin page's *Features* (a change there is
saved in the ini and takes effect when the server starts again). A new server
starts with the games, the high scores and the history, and without
Satellaview. The ini holds the keys, so the server keeps it readable only by
itself.

**Member cards.** A MiSTer makes a key of its own the first time
(`netplay/member.key` on its SD card; keep it with your backups) and logs in
with it by itself: nothing to type, no password, nothing secret sent. The
first MiSTer to use a name keeps it; anyone else using that name shows as
`Name~`, so nobody can play or score as someone else. The admin page's
*Players* lists the members and can block or remove one. `members=required`
makes a closed server: only members can play. Older MiSTer builds and Mesen
play as before, as guests.

**What the server keeps** is in `data/` next to the ini (and `bsx/` with
Satellaview): the players by name, a log of the matches (who hosted, who
joined, the game, how long, direct or through the server) and the scores, one
file a month, kept `history_months`. Nothing of it leaves the server. Files are
written so that a power cut never leaves one half written. The admin page's
*Players* shows who played what with whom, can forget a player, and downloads
a backup (a zip of `data/` and `bsx/`; not the ini, not the games). To put a
backup back: stop the server, unpack it next to the program, start it.

**Updates.** A release build of the server knows where its releases are
and checks them on its own: the admin page's *Updates* asks GitHub once a day
while the page is open (and with *Check now*) whether a newer release is out,
and *Install* fetches the server for this computer from it, checks it against
the release's signed list and that it starts, keeps the running one as
`netplay-server.old` (`netplay-server.exe.old` on Windows) beside it, and
restarts. Rooms open at that moment end. As a service (`install-linux.sh`)
systemd starts the new one; started by hand, the server starts it itself in
the same window. The server's folder must be writable by the server (the
service's is). `updates=off` and the server never contacts GitHub. A
modified build does not update itself.

Forward **port 7845, UDP and TCP**, in the router to the computer running the
server. Give it a fixed address in the router, and a name with for example
DuckDNS.

Rooms and games show in a web browser: `http://<server>:7845/`.
`netplay-server -make-catalog <folder>` prints catalog lines for the files in a
folder.

Each core gets the games of its own folder: NES the files in `roms/NES` and
directly in `roms`, SNES the files in `roms/SNES` (`.sfc`/`.smc`, up to 8 MB),
Game Boy 2P the files in `roms/GB` (`.gb`/`.gbc`, up to 8 MB).
Rooms are per core too: an SNES room only shows on MiSTers running the SNES core.
A Game Boy 2P room can hold two different games (one per Game Boy); its folder
on the MiSTer then has both files, and loading either one joins the room.
Arcade cores (jtframe cores built with netplay) never get games from the
server: each player loads the game's MRA with their own ROM zip, and the room
is matched on the md5 of the ROM as the MiSTer assembled it. The joining player
picks the room in the game's OSD (*Join room*) or in the Arcade list, folder
`_Netplay`. Arcade rooms show the core's name, e.g. `JTBUBL`, and are listed on
the status page's *Arcade* tab.
GBA (wireless adapter), Neo Geo and ao486 (network card) never get games from
the server either and have their own tabs on the status page. GBA and ao486
rooms match any game (GBA: each player runs their own game; ao486: the room is
a LAN); Neo Geo rooms match on the game's program. Join takes the open room by
itself; with ao486 only one room may be open at a time.

**ao486 rooms hold up to eight MiSTers.** For them (and only them) the server
is the room's network switch: every MiSTer's network card talks to the server,
which passes each frame on to the member it is for, or to all of them
(broadcast). So IPX games with three or four players (Doom) or up to eight
(Duke Nukem 3D, Warcraft II) work through the server. Everything in an ao486
room goes through the server, so put it near the players. The key works as for
every room.

Only put games in `roms` that you are allowed to share, such as your own games
and homebrew.

**Satellaview (BS-X).** The server also broadcasts a BS-X town to the SNES
core (Satellaview receiver): MiSTers loading a BS-X game (a `.bs` file or
`bsx_bios.rom`) fetch it with the same key and feed it to the core, so the
town shows the server's welcome text (`bsx_welcome=`, printable ASCII, at most
99 characters, `\n` for a new line). Your own broadcast goes in
`bsx/SatData` next to the ini: `BSXhhhh-N.bin` files as
[SatellaWave](https://github.com/LuigiBlood/sat_wave) exports them for Snes9x
(with `BSX0124-0.bin`, the channel map); they are sent as they are.
`netplay-server -export-bsx <folder>` writes the current broadcast as such
files. The broadcast formats follow SatellaWave (MIT, LuigiBlood). The BS-X
BIOS and BS games are not part of the broadcast: each player uses their own.
The admin page (`http://localhost:7845/admin`, this computer and the home
network only, password `admin_key` in the ini) edits the town: the welcome
text and buildings, with `{rooms}`, `{players}`, `{games}`, `{scores}`,
`{record}` and news from feeds (`{news}`, `{news:Name}`, `{latest}`: paste a
YouTube channel, a GitHub project, a subreddit or a web site and the server
finds its RSS/Atom feed). Its *Look* takes a logo and a heading font of your
own for both pages (or put `logo.png` and `heading.ttf` in `data/look/` by
hand); without them the pages use the server's own heading font, Netplay
Display, drawn for it (`fonts/display.py`).
A new town makes the BS-X reload it on every MiSTer in it ("The program is
about to begin", then back at Home), so the texts that change on their own
(the radio's song, who is in town, the scores, the news) reach a player at
most every `bsx_hold=` minutes (15; 0: at once). Rooms opening or closing,
the server's games, a new day and changes on the admin page go out at once.

**Scanned magazines.** The admin page's *Magazines* puts scanned magazines
you own on a shelf in the town (a building with the list *Magazines*): a CBR,
CBZ, CB7 (with 7-Zip installed), CBT, PDF, a ZIP or RAR of pictures, or a ZIP
of several magazines (one each). The server makes every page for the SNES in
the background, a few seconds a page on a Raspberry Pi. Quicker: on a
Windows PC put `make-magazine.bat` next to `netplay-server.exe` and drag the
magazines onto it, many at once; the PC makes them with all its cores into
`.npmag` files next to them (`netplay-server -make-magazine <files>` does the
same anywhere), and those go on the shelf as soon as they are uploaded. A
mark's text can be read from the scan with Tesseract when it is installed
(on a Raspberry Pi or Debian `sudo apt install tesseract-ocr`, with
`tesseract-ocr-swe` and so on for other languages).

## On the MiSTers

```ini
[netplay]
server=myserver.duckdns.org:7845
key=3f9c...
name=Alex           ; shown in the room list (at most 12 characters)
delay=4
bsx=server          ; Satellaview: the server's BS-X broadcast (sd: SatData on the SD card, off)
```

- **Open a room:** OSD **Netplay → Host**, load a game.
- **Join:** open the folder **_Netplay/Rooms** in the file browser, open a room
  and pick the game in it. (Or **Netplay → Join** and load the same game: you
  land in the room with exactly that game when it is the only one open; with
  several the server answers `<n> rooms with this game: pick one`.)
- The server's games are in **_Netplay/Server games**.
- The list is refreshed every 3 seconds; leave and re-open the folder to see
  new rooms.
