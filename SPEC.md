# NES_MiSTer Netplay — SPEC v1

Status: v1 against NES_MiSTer `49a0a66` and Main_MiSTer `0827165`. Built in
Quartus (timing OK) and tested on hardware: replay determinism (T5) and lockstep
over the internet between two MiSTers, directly and through the lobby server
(server on Windows 10). Hole punching and the relay fallback are also covered in T3.
This document is the definition of "done". Code that differs from the spec is a
bug in the code or in the spec — never change one without the other.

## 1. Goals and scope

**Goal v1:** two MiSTer boards play the same NES game, one player per board,
over UDP. Delay-based lockstep: both run exactly the same emulation; only
controller data is sent.

**In scope v1**
- 2 players, standard controller (8 buttons) on ports 1 and 2.
- Direct IP (LAN or port forwarding), configured in `netplay.ini`, and an
  optional lobby/relay server with UDP hole punching (`server/`).
- Desync detection (a CRC per frame) that stops the session with a clear error.
- Record/replay of local input (a determinism test without a network).

**Out of scope v1**
- Rollback, more than 2 players, Multitap, Zapper, Power Pad, microphone, SNAC,
  Famicom keyboard, FDS, NSF, Vs. System.
- Sending the ROM or the `.sav` from one player to the other (both must have
  the same file locally; a server may hand out games it is allowed to share).

### 1.1 Where the files go on the MiSTer (since v0.8)

- The netplay cores are in their own folder, `_Netplay/_Cores` (the main menu
  shows it as "Netplay > Cores", next to the menu's Host and Join (6N) and DOS
  Games), named `<CORE>_netplay_<build date>.rbf` like MiSTer's own
  (`NES_netplay_20261118.rbf`). v0.7 had them in `_Netplay` itself; Main
  looks for a core in `_Netplay/_Cores` first and then in `_Netplay`
  (`newest_core`), so an install netplay_on has not tidied still works. The
  arcade core is
  `_Arcade/cores/jtbubl-netplay_<date>.rbf`. Never in `_Console` or
  `_Computer`: a game shortcut (MGL, MiSTer_SAM) names a core without its
  date (`_Console/NES`), and Main takes the file whose name sorts last among
  `NES.*` and `NES_*` (`support/arcade/mra_loader.cpp`, `get_rbf`), which was
  `NES_netplay.rbf` up to v0.6. Netplay finds its system by the core's name
  in its configuration string and its build by the `V,` entry, never by the
  file name or folder; a core reload uses the loaded file's own path.
- `Scripts/netplay_on.sh` moves a core that is in `_Netplay` but not yet in
  `_Netplay/_Cores` there (the newest one), then removes the netplay cores
  older releases left in `_Console`/`_Computer` (only when a copy is in
  `_Cores`), the other versions in `_Netplay` and `_Cores`, and
  `_Arcade/cores/jtbubl-netplay.rbf`; other files there (test cores) stay.
  Our DOS game shortcuts in `_Netplay/_DOS Games` that name
  `_Netplay/ao486_netplay` get `_Netplay/_Cores/ao486_netplay` once that
  core is there (T3e-o).
- The release's settings are `netplay.ini.example` (the kit made with
  `make_kit.sh --keep-ini`), never `netplay.ini`: up to v0.7 copying the
  "SD card" folder replaced the player's `netplay.ini` (their `server=`,
  `key=`, `name=`). `netplay_on` copies the example to `netplay.ini` only
  when there is none (T3e-o).
- `tools/test_update.sh <kit>` puts every older release on a fake SD card
  with a normal MiSTer setup, the way its README said and with its own
  netplay_on, then the new kit over it all and the new netplay_on, and
  checks the result: the netplay binary active and the normal one kept,
  exactly the kit's netplay cores, the DOS shortcuts on a core that is
  there, the player's `netplay.ini` and own files unchanged, netplay_off
  and netplay_on again (release item 5e).
- `MiSTer_offline` is the user's normal Main binary (a netplay binary has the
  string `netplay.ini` in it, the normal one does not). netplay_on before v0.5
  saved the active netplay binary there on an update, and update_all does not
  bring it back (downloader trusts its own list of installed files). When
  `MiSTer_offline` is missing or a netplay binary, netplay_on (if the netplay
  binary is active) and netplay_off run `Scripts/.config/netplay/normal_main.py`:
  it fetches `MiSTer` from the distribution database (the `db_url` of
  `[distribution_mister]` in `downloader.ini`, or MiSTer-devel's) and installs
  it only when its MD5 matches the database; offline it takes downloader's
  `.MiSTer.old` if that is a normal binary. netplay_on switches anyway when it
  cannot; netplay_off then stops without changing anything (T3e-o).
- `ao486_netplay_install.sh` (15.5) copies the menu's game shortcuts that
  start `_computer/ao486` with a disk that has the netplay menu to
  `_Netplay/_DOS Games`, with the core `_Netplay/_Cores/ao486_netplay`
  (`_Netplay/ao486_netplay` when the core is only there); the originals keep
  the normal core. A copy that names either is ours: made again with the
  core's place, and the uninstall removes only those copies.

### 1.2 Updates (since v0.8; ROADMAP 5g, `research/uppdatering-fran-repot.md`)

The user 2026-11-29: "när vi ändå har öppet repo kan vi ha en check for
updates i både mistern och i servern", "bygg uppdateringen före v0.8 i
mistern och servern".

- **A release on GitHub carries** every file of `releases/<version>/github/`
  (`tools/make_update_assets.py`, run by `tools/make_release.sh`): the SD card
  files of the kit, flat and under names GitHub keeps as they are (`Bubble
  Bobble (US, Ver 5.1) [netplay].mra` as `Bubble.Bobble.US.Ver.5.1.netplay.mra`),
  `netplay_db.json.zip`, the four servers, `server-manifest.json` and
  `server-manifest.json.sig`, the zip with everything and `md5sums.txt`;
  nothing else (the kit zip is the zip's `SD card` folder again).
- **The database** is MiSTer Downloader's (its `docs/custom-databases.md`):
  `db_id` `misternetplay` (never changed), the commit's time as `timestamp`,
  every kit file but `md5sums.txt` and the drop-in with its path on the SD
  card, MD5, size and URL in its own release (`releases/download/<version>/`,
  which never changes), the dated cores tangled by kind (`misternetplay_NES_netplay`:
  an older one stays while a newer one fails), and all their parent folders.
  Downloader refuses `MiSTer`, `menu.rbf`, `MiSTer.ini`, `linux/` and the like
  for such a database: none is in it, nor `netplay.ini` (the kit has
  `netplay.ini.example`).
- **The drop-in**, `downloader_misternetplay.ini` in the root of the SD card
  (in the release's kit and its "SD card" folder, `tools/make_kit.sh
  --updates`): section `[misternetplay]`, `db_url` the repository's
  `releases/latest/download/netplay_db.json.zip`. Downloader reads every
  `downloader_*.ini` next to `downloader.ini` on each run (its
  `docs/drop-in-databases.md`), update_all runs downloader: from then on
  update_all brings the new netplay cores, `MiSTer_online` and the scripts, and
  removes the files of ours a newer release no longer has. Removing the file
  stops it; files copied by hand are not downloader's and stay (netplay_on
  removes older netplay cores, 1.1).
- **A new `MiSTer_online`** does not run by itself: the active binary is the
  copy in `MiSTer`. Main (`version_note.cpp` `online_note`) compares, once a
  start where the netplay messages show (the lobby or a netplay core), the
  binary running as `/media/fat/MiSTer` with `MiSTer_online` (the size, then
  the bytes) and says "Netplay: update_all brought a new version: run Scripts >
  netplay_on" when they differ; not when another binary runs (`main=` in
  `MiSTer.ini`) or there is no `MiSTer_online`. Nothing switches by itself.
- **An official Main** that downloader installs (a new MiSTer-devel release)
  replaces the netplay binary in `MiSTer`, as it did before the database:
  netplay is off then. netplay_off leaves an official `MiSTer` alone (no
  `netplay.ini` in it), and netplay_on keeps it as `MiSTer_offline` and puts
  the netplay binary back.

## 2. Architecture

```
NES core (FPGA)                         Main_MiSTer (ARM, Linux)
 rtl/netplay.sv  <-- DDR3 mailbox -->   support/netplay/netplay.cpp (own thread)
   frame tick, gate, input mux,           UDP, handshake, combining input,
   CRC, mailbox sequencer                 CRC comparison, record/replay
```

Ethernet is only on the HPS side. All communication between the FPGA and the ARM
goes through a mailbox in DDR3, the same pattern upstream already uses for the
Sun/HP9000/SGI Ethernet bridges (`support/sun/sun_enet.cpp`) and that the
RetroAchievements fork uses for NES.

## 3. Frame model (normative)

- **Frame tick** = the emulated moment the PPU's scanline counter
  (`scanline_ppu`, not the paused video copy) enters the VBlank start line
  (241 for NTSC/PAL). Detected as an edge on the emulated scanline, which is
  immune to `pausecore` because the counter stands still during a pause.
- **Frame 0** starts when the netplay module releases reset (SNES: when `RESET_N`
  rises, at the PPU's next `HVCNT_ATZERO`, see 10.2). **Frame k** (k ≥ 1)
  starts at tick number k.
- **Input for frame k**, `INPUT[k] = {p1, p2}`, applies from the start of frame k
  to the start of frame k+1. The game reads the controller through the normal
  strobe/shift logic in `NES.sv`; netplay only switches the source of
  `nes_joy_A`/`nes_joy_B`.
- **Lookahead:** the FPGA holds two fetched entries, slot 0 = `INPUT[base]` and
  slot 1 = `INPUT[base+1]`, where `base` = the first frame not started yet
  (0 in PRIME, `frame+1` in RUN). The fetch engine always fills the first empty one.
- At the start of frame k:
  1. `cur ← slot0` (= `INPUT[k]`), `slot0 ← slot1`, `slot1` is emptied.
  2. The FPGA samples the local controller and posts `LOCAL[k]`.
  3. The FPGA posts `CRC[k-1]` (for k ≥ 1).
- **Gate:** if `INPUT[k+1]` (slot 0) is missing when frame k starts, netplay
  requests `pausecore`. The pause enters VBlank right after the tick, at an
  instruction boundary, and releases only when the free-running video copy of
  the PPU has gone a full round: **every stall costs at least one whole frame**
  (a repeated picture). That is why input is fetched one frame ahead, and a
  pause is requested only when the data is really missing. If a tick still
  happens without slot 0, it is an **underrun error**: the module goes to ERROR
  and holds the pause.
- **PRIME** needs both `INPUT[0]` and `INPUT[1]` before releasing reset, because
  there is no VBlank (and so no chance to pause) between reset and the first tick.
- **Delay D** (frames, 2–15, default 2): the HPS writes
  `INPUT[k+D] = combine(LOCAL[k] here, LOCAL[k] from the peer)`.
  `INPUT[0..D-1]` are prefilled with 0 (no buttons) before the start. D = 1 is
  impossible (PRIME would wait for `LOCAL[0]`, which is posted only after PRIME).
- **Network budget without a stall** ≈ (D−1) frames from the peer posting
  `LOCAL[k]` until `INPUT[k+D]` is written here. More than that gives occasional
  stalls, not a desync.

## 4. Mailbox in DDR3 (normative)

Base: physical address **`0x3C000000`**, size `0x4000`. (Savestates use
`0x3E000000`, the RetroAchievements fork `0x3D000000`.) The FPGA reaches it
through a new channel 2 in `rtl/ddram.sv` (word address `ch2_addr[27:1]` =
`(0x0C000000 + off) >> 1`).

All fields are 64-bit little-endian words. Rings have 256 slots of 8 bytes,
slot = `frame & 0xFF`.

| Offset | Name | Written by | Contents |
| --- | --- | --- | --- |
| `0x0000` | `MAGIC` | FPGA | `0x313030504E53454E` ("NESNP001") after every core reset |
| `0x0008` | `STATUS` | FPGA | `[63:32]` frame, `[31:24]` state, `[23:16]` error, `[15:0]` stall counter |
| `0x0010` | `CTRL` | HPS (the FPGA clears it at power-on) | `[63:32]` = `0x4C525443` ("CTRL"), `[0]` enable, `[1]` run, `[15:8]` session id. Without the magic the word means "off". |
| `0x1000` | `LOCAL[256]` | FPGA | local input sampled at the start of frame f |
| `0x1800` | `CRC[256]` | FPGA | CRC-32 of the finished frame f |
| `0x2000` | `INPUT[256]` | HPS | input to apply in frame f |

**Tearing protection:** ARMv7 on the Cortex-A9 does not guarantee that a 64-bit
write becomes visible atomically. So *both* 32-bit halves carry the frame tag:

- `LOCAL`: `hi = {f[15:0], sess[7:0], joy[7:0]}`, `lo = {f[15:0], sess[7:0], joy[7:0]}`
- `INPUT`: `hi = {f[15:0], sess[7:0], p2[7:0]}`, `lo = {f[15:0], sess[7:0], p1[7:0]}`
- `CRC`:   `hi = {f[15:0], crc[31:16]}`, `lo = {f[15:0], crc[15:0]}`

An entry is valid only if the tag of both halves (and sess where present)
matches the expected value. The HPS fills all rings with `0xFFFF000000000000`
(the tags in the two halves differ, so the word never decodes) before setting
`enable` — not with 0, because 0 decodes as a valid `CRC[0]`.

**Power-on:** the FPGA first writes `CTRL = 0`, then `MAGIC`. DDR3 is not cleared
between cores; when Main_MiSTer sees `MAGIC` it knows `CTRL` is clean. An old
word from another core can never arm netplay (that needs the CTRL magic).

The `joy` byte has the same bit order as `nes_joy_A` in `NES.sv`:
`{Right, Left, Down, Up, Start, Select, B, A}` (bit 7 → bit 0).

### STATUS.state

| Value | Name | Meaning |
| --- | --- | --- |
| 0 | IDLE | netplay off, the core behaves as upstream |
| 1 | ARMED | enable=1, the core is held in reset, waiting for run |
| 2 | PRIME | run=1, fetching `INPUT[0]` |
| 3 | RUN | lockstep running |
| 4 | ERROR | error, the pause is held until enable=0 |

### STATUS.error (bits)

- bit 0 `UNDERRUN` — a tick happened without `INPUT[k+1]`.
- bit 1 `CTRL_DROP` — enable fell during RUN (a normal end, not an error for the HPS).
- bit 2 `RELOAD` — a ROM load started during PRIME/RUN.

### Session start (normative order)

The core's RAM is not deterministic after a normal reset (the CPU RAM is in
SDRAM and keeps its contents). So every session starts with a new ROM load with
RAM Clear = `$00` or `$FF`:

1. HPS: handshake with the peer (HELLO/HELLO_ACK) accepted.
2. HPS: clear the rings, write `CTRL.enable=1, run=0, session=s` → the FPGA goes
   to ARMED and holds the core in reset.
3. HPS: load the same ROM file again (`user_io_file_tx`). The loader clears RAM.
   The netplay module's state is not affected by the load in ARMED.
4. HPS: wait until the load is done + 1000 ms (so a `.sav` has time to load).
5. HPS: prefill `INPUT[0..D-1]` with 0, send/receive START, set `run=1`.
6. FPGA: PRIME → fetches `INPUT[0]` → releases reset → RUN, frame 0.

The netplay module is reset only at power-on (`init`), not on a ROM load.
A ROM load during PRIME/RUN gives the `RELOAD` error.

## 5. FPGA module `rtl/netplay.sv`

Ports (all on `clk`):

| Port | Direction | Description |
| --- | --- | --- |
| `reset` | in | power-on reset (`~init_reset_n` is *not* right — use the PLL's `locked`) |
| `downloading` | in | a ROM load is in progress |
| `scanline_emu[8:0]` | in | emulated PPU scanline (new port from `nes.v`) |
| `ppu_ce_emu` | in | emulated PPU clock enable (new port from `nes.v`) |
| `color[5:0]` | in | PPU pixel |
| `vbl_line[8:0]` | in | 241 (NTSC/PAL), 291 Dendy (Main_MiSTer refuses Dendy/Vs. in v1 anyway; an NES 2.0 header with "multiple regions" counts as NTSC, like the core's Auto) |
| `core_paused` | in | the core's `corepaused`, for the stall counter |
| `local_joy[7:0]` | in | local controller 1, raw (without the paddle masking of A), same bit order as `nes_joy_A` |
| `active` | out | 1 in ARMED/PRIME/RUN/ERROR |
| `hold_reset` | out | 1 in ARMED/PRIME |
| `pause_req` | out | 1 when slot 0 is missing in RUN, and always in ERROR |
| `joy_p1[7:0]`, `joy_p2[7:0]` | out | input for the current frame |
| `ddr_*` | — | ch2 to `ddram.sv` (addr, din, dout, req, rnw, be, ready) |

Rules:
- Everything on `clk`, no new clocks. The DDR arbiter already runs on `clk`.
- The fetch engine polls at most every `POLL_INTERVAL` clock cycles (parameter, default 256).
- `CTRL` is read at least once per frame in RUN and continuously (throttled) in IDLE/ARMED.
- CRC-32 (reflected, polynomial `0xEDB88320`, init `0xFFFFFFFF`, no final XOR)
  is fed with `p1` and `p2` at the frame start and with `{2'b00, color}` on every
  `ppu_ce_emu` from the **first tick** on. So frame 0 hashes only its inputs:
  right after reset the PPU stays in reset for a number of clocks that depends on
  where PRIME ended in wall-clock time. Cleared at every tick.
- When the module goes to IDLE, pending `LOCAL`/`CRC` writes are dropped.

## 6. Changes to existing files (minimal)

- `rtl/nes.v`: two new output ports, `scanline_emu = scanline_ppu`, `ppu_ce_emu = ppu_ce`.
  PAL's 5-cycle counter (`cpu_tick_count`) is cleared during reset, so the
  CPU/PPU phase after reset does not depend on when reset was released.
- `rtl/ddram.sv`: new channel 2 (channel 1, savestates, has priority). Read data
  is now also taken when `DDRAM_BUSY` is high in the same cycle (Avalon allows
  it; upstream lost the word and hung — this affects savestates too).
- `NES.sv`: instantiate `netplay`, OR `pause_req` into `pausecore` and
  `hold_reset` into `reset_nes`, mux ports 1/2. While `active`: cheats,
  savestates, OSD pause, multitap, Miracle Piano, OSD reset and the user button's
  reset are off; bits D1–D4 on both ports (microphone, SNAC, Zapper, paddle,
  Power Pad, Famicom keyboard) read as idle — they are local hardware the other
  player does not see.
- `files.qip`: add `rtl/netplay.sv`.
- `sys/` is **never** changed.

## 7. HPS side `support/netplay/`

- `netplay_proto.{h,cpp}` — packet format, mailbox words, settings checks.
- `netplay_session.{h,cpp}` — the session engine (host/join/record/replay):
  handshake, arming, combining into `INPUT[k]`, CRC comparison. No OS calls: the
  mailbox is a pointer and the network is behind `Transport`, so everything is
  tested on x86.
- `netplay.{h,cpp}` — MiSTer integration: `netplay_start/stop/poll`, own
  pthread, `shmem_map(0x3C000000, 0x4000)`, UDP socket, reading the ini file,
  the lobby.
- `fpga_io.cpp`: `netplay_stop()` first in `fpga_load_rbf()`, before the FPGA is
  reprogrammed (the next core may use the DDR3 where the mailbox is), and first
  in `app_restart()`, before the process exits. It is the stop that saves a recording.
- `user_io.cpp`: `netplay_start()` when a core named `NES` or `SNES` starts
  (only the netplay core: its `CONF_STR` has the option `Netplay`; the upstream
  core of the same name never starts netplay.ini's mode),
  `netplay_stop()` on a core change, `netplay_poll()` in the main loop and
  `netplay_note_file(name, index, opensave)` in `user_io_file_tx`. Only OSD index
  1 (the game slot) starts a session; BIOS (0, 2) and palette (3) are ignored.
  The reload at the session start uses the same `opensave`, so the `.sav` is loaded.
- A new session waits until the FPGA reports IDLE (and writes CTRL=0 meanwhile),
  so an immediate restart cannot arm before the core has seen CTRL=0.

### Configuration `/media/fat/netplay.ini`

```ini
[netplay]
mode=host          ; host | join | record | replay | off
peer=192.168.1.20  ; join: the host's IP. host: empty = accept the first peer
port=7845
delay=2
file=              ; record/replay: empty = one file per game, netplay/<ROM name>.npr
server=            ; optional netplay-server host[:port], see "Server and lobby"
key=               ; the server's key
name=              ; player name in the lobby (at most 12 characters)
direct=yes         ; no = everything through the server, no hole punching
member=on          ; off = no member card (see "Members")
notify=on          ; off = no notice in the main menu when a room opens
bsx=               ; Satellaview: server (the default with server=), sd or off
bsx_keep=off       ; on = a program from the town stays on the SD card
server_pin=        ; the server's TLS fingerprint; empty = kept the first time
```

The host plays port 1, the join plays port 2.

The OSD option **Netplay** in the NES core (status `[89:88]`): `netplay.ini` (0,
default: `mode=` applies), `Off`, `Host`, `Join`. It is read when a game is
loaded, so it can be changed without reloading the core. IP, port and delay
always come from the ini file; it is not needed for Host (default: port 7845,
delay 2), but Join needs `peer=`. The netplay thread starts only when a game is
loaded with a mode other than Off.

### Server and lobby (`server/`, `netplay-server`)

An optional meeting point. With `server=host[:port]` and `key=` in `netplay.ini`,
Host/Join get a room list instead of an IP address. The server pairs the
players, and they then try to talk to each other directly (UDP hole punching);
when that does not work, the server forwards the session packets. Only the
server's computer needs an open port. `peer=` is not used then. Without
`server=` everything is as before (direct IP).

**A server with two addresses.** The server answers each player from the
local address the player sent to (Linux: `IP_PKTINFO`, also for IPv4 on its
dual-stack socket; `server/udp_local.go`). Otherwise a computer with two
addresses on one network (two network cards, as a Pi with both its cable and
its Wi-Fi up) answers from the one the system picks, and a MiSTer that asked
the other drops it: Main's socket is connected to the address it asked, as a
router's NAT mapping is. It keeps at most 65 536 players' local addresses and
forgets one 30 s after it was last heard (twice the time a place is kept).
On Windows and macOS the
server answers as the system picks, as before.

**Names.** `name=` in `netplay.ini` (default `MiSTer-` + the last four hex
digits of the network card's MAC). Allowed: `A-Z a-z 0-9`, space and `-_.`, at
most 12 characters (the server cuts longer ones, also from older MiSTers and
Mesen). Common Latin letters with accents (å ä ö à á â é è ü ø and
their capitals) become the letter without the accent; anything else is
dropped. The name shows in the room list, in the OSD ("Netplay: Alex joined",
"Netplay: direct connection to Alex", "Netplay: playing with Alex (delay 4,
direct)" or "... through the server") and on the server's web page.

**The folder.** At core load a tmpfs is mounted at `<games folder>/_Netplay`
(48 MB, `noexec,nosuid,nodev`), with two subfolders. On the SD card only the
empty mount point `_Netplay` (and `netplay/index-<core>.txt`) is created; games
and rooms are in RAM.
- `Server games/`: the server's games, fetched with an md5 check, at most 32 MB in total.
- `Rooms/`: one folder per waiting room, `<name> - <game>/`, with the game in it
  under the host's file name, `<game>.nes`. So the `.sav` is
  `saves/NES/<game>.sav` on both sides (the session needs the same `.sav` on
  both). Refreshed every 3 seconds (the file browser re-reads a folder when it
  is opened). The game comes from `Server games/` or an own copy with the same
  md5 (searched in the games folder, `.nes` up to 4 MB, not in zip files; cached
  in `netplay/index-<core>.txt`, only entries whose file has the same size and
  time are used). Rooms whose game is missing, or does not fit, show as an empty
  folder `<name> - <game> (missing game)`. The room one has picked is not removed
  until the session is over (the ROM reload needs the file). One's own room is
  not listed.

**What happens when a game is loaded** (mode = the OSD option, else `mode=`):

| Loaded from | Mode | Result |
| --- | --- | --- |
| `_Netplay/Rooms/<room>/` | anything but OSD `Off` | joins that room |
| anywhere else | Host | opens a room with the game (host) |
| anywhere else | Join | joins the waiting room with the same game (md5) when there is exactly one; with several the server answers `ERR <n> rooms with this game: pick one` (the player picks a room, nobody is matched with a stranger by chance), with none `ERR no room with this game` |

**The menu's Host and Join** (ROADMAP 6N, `support/netplay/menu_mgl.cpp`;
the main menu, with `server=`). Main keeps two RAM folders in `_Netplay`, which
the menu shows as **Netplay > Host** and **Netplay > Join** (only folders with a
leading `_` show, without it). They are tmpfs mounts on the empty folders
`_Netplay/_Host` (2 MB) and `_Netplay/_Join` (1 MB), kept by the main menu's
lobby (the arcade rooms' thread, SPEC 12.5). Only the systems whose netplay
core is in `_Netplay/_Cores` (or in `_Netplay`, section 1.1) count: NES
(`NES_netplay_*.rbf`), SNES (`SNES_netplay_`) and Game Boy 2P
(`GAMEBOY2P_netplay_`).
- **Host** has a folder per system (`_NES`, `_SNES`, `_Game Boy 2P`) with an MGL per server game (`/roms?core=`, asked again every 30 s, at most 500 per system), named after the game without its extension.
- **Join** has an MGL per waiting room of those systems (`/rooms`, every 3 s, at most 100), named "`<host> - <game> (<system>)`" (the names cleaned as the core's own Rooms folder does; the same name twice gets " (2)").
- **An MGL** is `<rbf>_Netplay/_Cores/<core>_netplay</rbf>` (the folder its core was found in: `_Netplay` on an older install; the menu's own MGL rule takes the largest name, the newest core) and `<netplay kind="game|room" id="<md5|room id>"/>`. The menu skips the element. A file changes only when its text does: written whole, then renamed.
- **Picking one** loads the core; its Main reads the MGL it was started from (`get_rbf_path()`, an MGL under `_Netplay/_Host/` or `_Join/`, our element only: a game's 32 hex digits, a room's 8) and does what the town's matchmaker does (`bsx_go_poll`, kept in memory). It gets the game from "Server games" and hosts it (Netplay set to Host), or joins the room once the lobby lists it (Netplay set to Join, whatever the OSD said), loading it as the OSD does: slot 1 with its save (`opensave`), and for Game Boy 2P the extension's number in the index. It says "Getting the game: you host it. Others join in Netplay > Join." or "Joining the room...", and gives up after 30 s ("That room is gone.").
- **Notices** (part 3; a hook in `menu.cpp`, the rest in `support/netplay`): a waiting room of those systems that opened while the main menu shows is news once. The lobby's first answer only primes: the rooms already there are no news, and a room that went is forgotten.
  - The notice is "`<host> hosts <game> (<system>)`" and "Netplay > Join", shown top left in the box `Info()` draws, for 5 s, when the menu rests: no key for 3 s in its core list, or the menu hidden after `osd_timeout`.
  - A key or the time gives the menu back, drawn again.
  - At most 4 wait. None while another core runs.
  - `notify=on|off` in `netplay.ini` (default `on`), and a switch first in Join: "`+ Notices on`" or "`+ Notices off`" (an MGL without a core). Picking it switches, writes `notify=` into `netplay.ini` (that line replaced, else added after `[netplay]`; written whole, then renamed) and shows the folder again. It is not added to the recent list.
- **Without `server=`** the two folders go (unmounted, the empty folders removed), so the menu shows no empty Host and Join.
- A Main without this (an official one) shows the empty folders, and an MGL from them only loads the core.

**Control protocol (UDP, same port).** Packets starting with `NPS1` are for the
server; fields are separated by tabs (`\t`). Everything from the server and from
other players is untrusted: lengths and characters are checked, anything
invalid is dropped.
- **The key field** of a REG or BYE is the players' key itself (older
  MiSTers, Mesen), or, from a MiSTer that has met the server over TLS (see
  Encryption), `h1:<nonce>:<mac>`: the nonce 16 hex digits the server gave
  the sender's address, the mac the first 16 bytes of HMAC-SHA256 with the
  key over the nonce, a tab and the packet without its key field
  (`<nonce><tab>NPS1 REG<tab>room<tab>role...`), as 32 hex digits. The key
  never travels in clear from it. The nonce is HMAC-SHA256 with a secret the
  server makes at each start over the address (an IPv6 address by its /64)
  and the 5 minutes; the one of the 5 minutes before still goes. A right mac
  over another nonce (the MiSTer's first REG, with zeros; one 10 minutes old;
  the server started anew; a packet played again from another address) gets
  `ERR nonce <this address's nonce>`, and Main sends the REG again with it at
  once, saying nothing. So a captured REG or BYE does nothing from another
  address, nor after 10 minutes, and nothing is kept per address. No time
  from the MiSTer (it has no clock with a battery). A wrong mac is
  `ERR wrong key`.
- `NPS1 REG` key room role name local-address core md5 game → `NPS1 OK` role
  `waiting|paired` room-id, or `NPS1 ERR` and the reason as a field of its
  own (`NPS1 ERR<tab>no room with this game`; until 2026-11-24 the server
  sent a space there, and neither Main nor Mesen showed the reason). `room` is the host's random id
  (8 hex digits) or `*` for a join without a room (match on md5, only when
  exactly one room waits with it); after OK the
  join sends the room's id instead of `*`. REG is sent every second until OK,
  then every 3 seconds. A role is free after 15 s of silence; when a new address
  takes over the place, the old one no longer counts.
- `NPS1 PEER` name public-address local-address token: the server sends it to
  both when the room is paired, and on every REG after that. The local address
  is the other player's own claim and is used only if it is private (10/8,
  172.16/12, 192.168/16, 127/8, 169.254/16); multicast and broadcast never.
  Once a session packet has arrived, the token no longer changes (a new PEER
  then belongs to someone else's session).
- `NPS1 PUNCH` token / `NPS1 PUNCHACK` token: between the players, to the
  candidate addresses, every 100 ms for 5 s, then every second; once the direct
  path exists, every 500 ms to it. A PUNCH is answered with a PUNCHACK to the
  sender. Only a PUNCHACK with the right token (the path works both ways) makes
  the address it came from the direct path; it may differ from what the server
  saw. Session packets go through the server until then, and back through the
  server if nothing has arrived on the direct path for 2 s (hole punching goes
  on). Session packets are accepted from the server, the direct path and the
  candidate addresses (not the latter with `direct=no`).
- `NPS1 BYE` key room role: the room/place is freed at once when a session ends.
- No hole punching: `direct=no` in `netplay.ini` (everything through the server).

**HTTP (TCP, same port number), all with `?key=` except the status page `/`
while `public_page=yes` (the default; `no` asks for the key there too):** `/roms` (`md5 size name`),
`/rom?name=`, `/catalog` (`md5 name`: versions everyone brings themselves; a
game loaded in server mode that is neither there nor among the server's games
gives the OSD message "not the server's version of this game"), `/rooms?core=`
(one line per room, tab-separated: id state core md5 name game opponent), `/`
(web page with rooms and games), its look from `/look/logo` and `/look/heading`, 16.5).

- The HTTP fetches wait in 200 ms steps that are interrupted by a core change
  (2 s to connect, 5 s without data); the server's address is looked up once per
  core load.
- Test (T3): `run_udp_test.sh` against a real server: the host loads one of the
  server's games with Host, the join picks the room in `_Netplay/Rooms/`; a direct
  path and the names are required. The same with `direct=no` (relay), with
  Join + the same game (matching on md5), and with the same `.sav` on both sides.

**Features** (`server/features.go`, ROADMAP 6M). Netplay (the lobby and the
relay) is the server; the rest are features, each one line in
`netplay-server.ini`, `on` or `off`, read when the server starts:
- `games=` (on): `/roms` and `/rom` hand out the games in `roms=`; off: 404
  "this server hands out no games".
- `scores=` (on): the high scores (17): `/scoredef`, `/score`; off: neither.
- `history=` (on), `history_months=` (12, 1-120): the history below.
- `bsx=` (off in a new ini): Satellaview (16). Off: `/bsx`, `/bsx/ch`,
  `/bsx/vote` and `/bsx/radio` do not answer, the news feeds are not fetched,
  the boss's clock does not run, nothing is written into `bsx_dir`, and the
  admin page hides its sections and refuses their forms. An ini from before
  these lines (no `bsx=`) has Satellaview on exactly when
  `<bsx_dir>/town.json` exists.
- `events=` (off in a new ini; the user 2026-11-28: "hela detta boss och
  event grejerna kan vara en del av en modul man kan slå på och av ... en på
  och av i ini filen"): with Satellaview, the boss and its fight, the armory
  (heroes, levels, gear), boss rushes, own bosses and the arena's duels.
  Off: none of them is made (the boss's clock does not run, the fight's and
  the arena's channels do not answer, the buildings' lists boss, fight, rush
  and arena give nothing, the member card has no boss fights, the admin page
  has no Events section). An ini from before it (no `events=`) has them on
  exactly when `<bsx_dir>/boss.json` or `heroes.json` exists.
- `data_dir=` (`data`): the history, the admin page's log and, on a server
  that did not have them in `bsx_dir` (`scores.json` or `scores/` there), the
  high scores.
A new ini is created with these lines and private (mode 0600: it holds `key`
and later `admin_key`); every start makes it private again. The server's log
names the features at start ("features: netplay, games, scores, history (off:
bsx)"). The admin page's Features shows each: what it does, on or off now, a
button that changes its line in the ini (the comment after the value kept; a
later line with the same key made a comment; only these four keys, only `on`
or `off`) and "after a restart" when the ini differs from what runs.
`admin=off` is only in the ini.

**Storage** (`server/store.go`). A crash or a power cut at any moment leaves
each file whole, the old version or the new one (a Raspberry Pi losing power,
a MiSTer's FAT card): a file is written to `<path>.new`, flushed to the disk,
renamed over `<path>`, and the folder flushed. A document (the town, articles,
polls, the live quiz, radio, board, boss, armory, feeds, news line, scores,
players) also keeps the version before it as `<path>.bak`; reading takes
`<path>`, else `<path>.new`, else `<path>.bak`, the first that decodes (an
empty file counts as missing). A document removed (the boss gone, the live quiz
over) goes with its other versions. Files are 0600 and new folders 0700
(Windows keeps its own rights). The admin page's log (`audit.log`) is at most
1 MB, and the one before it (`audit.log.1`).

**History** (`server/history.go`, ROADMAP 6M P1). With `history=on` the server
keeps who played what with whom, and the scores: `<data_dir>/log/YYYY-MM.jsonl`
(UTC months; one JSON event a line, only appended, flushed to the disk once a
second) and `<data_dir>/players.json` (the players: a member by their member
number, `#NP-XXXX-XXXX`, with the latest name they went by; a guest by name,
lower case; first and last seen).
- **The numbers follow the card** (member cards on): an event has the
  players' member numbers (`m`, as `p`; "" a guest) when their REG or request
  had a good ticket. A member's matches and scores under any name are one
  player; a name's events without a number (from before member cards) are the
  member's who has that name now; a name with `~` (someone without that
  member's card) is no player of its own. A freed name never takes anyone's
  numbers along.
- A **match** comes from the relay, with nothing new from the clients (MiSTer,
  Mesen or anything that speaks the lobby): the room's host is player 1 and
  its join player 2 (`p`), the game (`core`, `md5`, `game`), when the server
  paired them (`start`), the length (`sec`), the session packets the server
  relayed (`relay`), how it ended (`end`: `bye` the join's BYE, `closed` the
  host's, `gone` 15 s of silence, `new` another join took the place). A pairing
  shorter than 5 s is no match (a failed connection). "Direct" on the pages:
  fewer relayed packets than 600 or 15 a second of its length.
- A **score**: every score `/score` accepts (`p` the name, `md5`, `game`,
  `score`).
- A player is **seen** at a pairing, a score and a fetch of the town (`/bsx`
  with `name=`); last seen moves at most once a minute, `players.json` is
  written at most once a minute. A visit makes no guest of its own (anyone
  with the key could add names without end): a guest's row comes with a
  match or a score, a member's with a visit too.
- **Limits:** the relay only queues an event (1024 waiting; a full queue
  drops, counted without the history's lock, so the relay never waits on the
  disk); a host address starts at most 60 matches an hour; at most 5000
  events are written a day and 64 MB a month; each limit says so once a day in
  the server's log. A line over 2 KB is not written.
- At start the months kept are read back (a broken line skipped) into each
  player's numbers (matches, time, the game played most, the player played
  most with, scores) and the server's (matches today, this week and its hours,
  in the months kept). Months older than `history_months` are deleted at start
  and once a day.
- The admin page's **Players** (history on): those numbers, the players
  (latest seen first), the latest 50 matches (ended, player 1, player 2,
  game, time, direct or through the server); a member's row shows their
  number, a guest's says guest. **Forget** takes a player out of
  `players.json`, their scores out of the log and their name out of their
  matches (the other player keeps the match; the months' files are written
  anew); a member's Forget takes all of theirs, under any name, and the name
  leaves the high score lists, the record and the weeks. **Download a backup** (a POST with the page's token) sends a zip of
  `data_dir` and `bsx_dir` (regular files only, no link followed; not the ini,
  not the games).
- `{matches}` in the town (16.5): the latest three matches of the last 24
  hours ("Alex and Bo: Contra, 34 min."; the names only with
  `public_page=yes`, as `{rooms}`; none: "No matches today.").

**Members** (`server/members.go`, ROADMAP 6M P2; `members=` on, required or
off, on in a new ini). A member card per MiSTer: an Ed25519 key it makes once
(`netplay/member.key`, never sent); its public key is the member, shown as a
member number (`NP-` and 8 base32 characters of its SHA-256). It logs in
without anything to type:
- `GET /hello?key=` → `NPH1 <server id> <nonce> <caps>` (tab-separated; the
  server id is random, made once, `<data_dir>/server.id`; the nonce lives
  2 minutes; caps `members` or `members,required`, and `,t2` from a server
  that takes a REG's ticket as its MAC, H2c below).
- `POST /login?key=` with `id` (the public key, 64 hex), `nonce`, `name` and
  `sig` (128 hex), the signature over `NPID1\n<server id>\n<nonce>\n<name>`
  → `NPL1 <ticket> <name> <member number> <seconds>` (a ticket for 24 hours),
  else 403 with why (no such hello, a bad signature, a blocked card). A nonce
  counts once and lives 2 minutes: a login is fresh without the MiSTer's
  clock (which can be wrong without the network's time). At most 20 hellos and logins a minute from one
  address, 1024 nonces waiting, 4096 tickets.
  `GET /whoami?key=&t=` → `NPW1 <name> <number>` for a good ticket, else 403
  `unknown ticket (log in again)` (same limit as hello and login): a MiSTer
  asks every 10 minutes, so a ticket the server forgot is noticed without a
  session's REG.
  The tickets survive a restart: `<data_dir>/tickets.json` keeps each one's
  hash (SHA-256), member and end, never the ticket itself (a restart that
  forgot them showed a member as `Name~` until their MiSTer logged in again).
- **Names:** the first key with a name keeps it (`<data_dir>/members.json`); a
  new key asking for a taken name gets the first free of `name2`, `name3` ...;
  a member asking for a name another member has keeps their own. The name
  the server answers is the one the member goes by. A card with no name (or
  nothing of it a name) gets `MiSTer-` and four letters of its number, not
  `player`. A taken name is never given out: past `name999` a card gets
  `MiSTer-` and letters of its number (then random ones), and the names the
  server gives the nameless (`player`, `someone`, `guest`, `admin`) are never
  a card's.
- **The card is the whole public key.** The member number (40 bits of its
  hash) is for people to read; the history, the armory, the limits and the
  Member Office key everything by the key itself (a day of history kept by
  number, 2026-11-23, is read as the card's at the start).
- **Limits on cards:** at most 10 new cards from an address a day (429), 20000
  members, 8 nonces waiting for an address; a card holds its newest 2 tickets
  (logging in again pushes only its own out; a full table answers "busy").
  `members.json` and `tickets.json` are written outside the lock the relay
  uses, so a login never holds up the session packets.
- **The ticket** goes with a member's requests (`t=` on `/bsx`, `/bsx/ch`,
  `/bsx/vote`, `/score`) and in its REG as a 10th field `t=<ticket>` (only to
  a server whose hello said `members`: a REG of 9 fields stays as it was for
  Mesen and older Mains). A REG with `h1:` (see Encryption) to a server whose
  hello said `t2` carries `t2=<id>:<mac>` instead (H2c), so the ticket never
  travels over UDP: the id is 16 hex digits of SHA-256 over `NPI1` and the
  ticket's hash (SHA-256 over `NPT1` and the ticket, 64 hex digits, what
  `tickets.json` keeps), the mac the first 16 bytes of HMAC-SHA256 keyed with
  that hash over h1's nonce, a tab and the packet without its key and ticket
  fields (`<nonce><tab>NPS1 REG<tab>room<tab>...<tab>game`), as 32 hex
  digits. The h1 mac covers the t2 field, and the nonce makes a captured
  `t2` worthless from another address or 10 minutes on. A t2 the server
  cannot match (another nonce, other fields, a ticket it does not know or
  that lapsed, or no `h1:` to take the nonce from) is no ticket. The hash is
  the key of the mac, so `tickets.json` is as secret as the tickets for their
  day (0600, next to the TLS key). A `t=` ticket in clear still goes (older
  Mains), and the log's room line says "(the ticket in clear)". A carded
  REG's `OK` has a 5th field: `member` (the
  ticket is good) or `login` (log in again: the server started anew, or a day
  went by). With a good ticket the member's own name is used whatever the
  request says.
- **Without a ticket** a name a member has shows as theirs with `~` (`Bo~`),
  in the room list, the matches and the town (never a player of its own in
  the history's players or numbers); nobody can play, vote or score
  as a member without their card. A carded REG whose ticket a closed server
  does not know gets `ERR login: ...` (Main drops the ticket, and the member
  thread logs in again at once). `members=required`: no room (`ERR members
  only: this server needs a member card`; Main says it only when it lasts 10
  s, since a REG can go before the card's first login and while it logs in
  again; a host's OK after an ERR during the session says nothing either) and no `/bsx`, `/score` or vote
  (403) without a good ticket. `members=approve`: the same, and a new card is
  kept waiting (its login: 403 `this member card waits for the admin's
  approval`, no ticket; at most 256 waiting, then 429) until the admin
  approves it. `members=off`: names as they come, no `/hello`. Open server:
  `off` or `on`; closed: `required` or `approve`.
- **Nothing secret crosses the network:** to a server with TLS the ticket
  travels only inside TLS and, in a REG, as its MAC (`t2`, H2c); to one
  without, a sniffed ticket ends within a day and only names that member; the
  key never leaves the MiSTer; a signed login
  cannot be replayed. Not covered: a server one connects to on purpose could
  pass a login on to another server within the nonce's 2 minutes (signed
  servers, ROADMAP 6J, would close it).
- The admin page's Players (shown with the history or member cards on)
  lists the members (name, number, since, last login or never), the waiting
  ones first: **Approve**, **Turn away** (gone), **Block** (the card stops
  working here, its tickets end), **Unblock**, **Remove** (the name is free;
  that MiSTer becomes a new member when it logs in again; the matches and
  scores stay under the name), **Remove and forget** (also the history's
  forget: the scores go and the name leaves the matches).
- **New member** (admin): the server makes a key, adds the member (approved)
  with the name given (or a free variant) and sends `member.key` (the key's
  seed as 64 hex digits, as Main keeps it) as a download, this once; only the
  public half is kept. It goes on their SD card as
  `/media/fat/netplay/member.key`.
- **Main** (`support/netplay/member.cpp`, Ed25519 from Monocypher 4.0.2 in
  `lib/monocypher`; `member=off` in `netplay.ini` turns it off): the key is
  `/media/fat/netplay/member.key`, 64 hex digits, made from `/dev/urandom` the
  first time (written whole, then renamed; mode 0600); a damaged file is never
  replaced (no card, an OSD line says so); a file that cannot be read counts
  as one, and only a missing one makes a new key (a `.new` left by a power
  cut before the rename is the key). One thread (`member_start` at core
  load, for every core with `server=`; `member_stop` does not wait for it)
  logs in and renews the ticket before its end (10 minutes before, half the
  time for a short one); a ticket still good is kept while a renewal fails.
  A server without `/hello` is asked again after 10 minutes, a card refused
  (blocked, waiting for approval, a bad key) after 10 minutes, a failed login
  after a minute; a gone hello (the server started anew) is asked again at
  once; a login the caller stopped is not a failed one. Every 10 minutes it
  asks `/whoami`: a ticket the server forgot (a block, its tickets lost) is
  dropped and the next login gives a new one (a server without `/whoami`
  is not asked again). Everything else reads
  the ticket from memory: the session's REG (checked once a second, built
  again when the ticket changes or ends; a `login` answer drops that ticket,
  not a newer one), the BS-X thread (`/bsx`, `/bsx/ch`, `/bsx/vote`) and the
  high scores' thread (`/score`, with the card's key and name). The OSD says
  once when the server gave another name ("Netplay: Alex is another member's
  name here: you are Alex2") or no card ("Netplay: no member card here
  (...)").

**HTTP limits:** 10 s for a request's head, 10 min for a whole request (the
admin page's uploads), 2 min for an idle connection, 64 KB of headers; no limit
on writing (the radio streams for hours).

**Version** (`server/version.go`, `support/netplay/version_note.cpp`; the
user 2026-11-29: a warning when a server is not from this project, without
naming the repository). A release build carries its version and "release"
(`tools/make_release.sh`: `server/build.sh` with `NETPLAY_VERSION` and
`NETPLAY_RELEASE=1`, `-ldflags -X`; Main with `make NETPLAY_VERSION=`); any
other build says "dev" and "modified". `GET /version` (no key):
"netplay-server v0.8 release" or "netplay-server dev modified";
`netplay-server -version` prints the same; the status page's line and the
admin page's Overview show it ("a modified build, not an official
release"). Main asks it once a server, when the lobby starts, and a release
Main (not "dev") posts a notice: "the server is a modified build, not an
official release", "the server is older than this MiSTer (v0.8): update it"
(no `/version`), "server v0.9, this MiSTer v0.8: versions differ", or "does
not say its version" (another answer, or a version not of letters, digits,
'.' and '-' within 16). The MiSTer reads every server's data as untrusted
(bounds, limits, names cleaned; the parsers fuzzed:
`support/netplay/test/fuzz`, SPEC T3f).

**Updates** (`server/update.go`, `admin_update.go`; 1.2; ROADMAP 5g). A
release build has the repository (`NETPLAY_REPO`, `vivitheblackmage/misternetplay`)
and the public half of the update key (`NETPLAY_UPDATE_KEY`, ed25519) built in
(`server/build.sh`, `-ldflags -X`); the private key stays on the computer that
makes releases (`NETPLAY_SIGN_KEY`, on E:, never in a repository or release;
`tools/check_private.sh` looks for it). `updates=on` (Features, the default)
gives the admin page the section Updates:
- **The check:** `GET https://github.com/<repo>/releases/latest/download/server-manifest.json`
  and `.sig` (at most 64 KB; no API, no token; User-Agent `netplay-server/<version>`),
  at most once a day while the admin page is opened (in the background) and
  with Check now. The signature must verify with the key built in; the
  manifest is `{"format":1,"version":"vX.Y","files":{<platform>:{"name","size","sha256"}}}`,
  the platforms `windows-amd64`, `linux-amd64`, `linux-arm64`, `linux-armv7`,
  each name the release's server file of that platform. A release is newer
  when its `vX.Y[.Z]` is greater (never the same or older; anything else is
  not a release). The Overview's Version says "vX.Y is out".
- **Install** (POST with the page's token): the platform's file from
  `releases/download/<version>/` into the program's folder
  (`.netplay-server.new`, on Windows `netplay-server-new.exe`), its size and
  SHA-256 as the signed manifest says, then `-version` must answer
  "netplay-server <version> release"; this program becomes `<file>.old` (the
  one before removed) and the new file takes its name. Then, after the
  page's answer, the restart: under systemd (`INVOCATION_ID`;
  `install-linux.sh`: `Restart=always`) the program ends and systemd starts
  the new one; otherwise the new one is started with the same arguments and
  `NETPLAY_RESTARTED=1` (it tries its ports again for 20 s) and this one ends.
  Rooms open then end. A folder the server may not write in, a container
  (`/.dockerenv` or pid 1), a modified build or one without the repository
  say why instead of Install. The Log notes checks and installs.
- `updates=off`: no section, and the server never contacts GitHub.

**Encryption** (`server/tlsport.go`, ROADMAP 6H, H2). TLS on the players'
TCP port besides plain HTTP (`tls=on`, the default): the server looks at the
first byte of each connection (0x16 begins a TLS handshake, anything else is
plain HTTP as before, for older MiSTers and Mesen; one that sends nothing in
10 s is closed, each in its own goroutine), so no other port needs
forwarding. TLS 1.2 and 1.3. The certificate is the server's own: ECDSA
P-256, self-signed, valid 20 years, made at the first start in the data
folder (`tls-cert.pem`, `tls-key.pem`, 0600) and never replaced on its own: a
pair that is there but cannot be read, or half of one, leaves TLS off with
the reason in the log. Its fingerprint (SHA-256 of the certificate, 64 hex
digits) is in the log and on the admin page (Features, Encryption, in groups
of four). A MiSTer keeps it the first time it connects and refuses another;
`server_pin=` in `netplay.ini` gives it ahead (Main, H2b).
- **Main** (`support/netplay/http_req.cpp`, BearSSL 0.6 in `lib/bearssl`,
  built as a static library so only what is used goes into the binary):
  every request to the server (the lobby's `/rooms`, `/roms`, `/rom`,
  `/catalog`, the member card, the town, the high scores, the radio's
  stream) tries TLS 1.2 first. The certificate is taken by its fingerprint,
  not by an authority: the first time a server answers with TLS its
  fingerprint is kept in `/media/fat/netplay/servers.txt` ("host:port
  fingerprint" a line, written whole and renamed), and from then on only that
  certificate is taken, and never plain HTTP (no way down for someone on the
  way). `server_pin=` (64 hex digits, spaces or colons allowed, as the admin
  page shows it) goes before the file's line for the `server=` server. A
  certificate that is not the one kept stops the request, and the OSD says
  once "Netplay: the server's certificate is not the one kept
  (netplay/servers.txt)"; the line has to be removed by hand. A server never
  met over TLS whose handshake fails (an older one: not a byte in 3 s, or not
  TLS) gets plain HTTP, and TLS is asked again after 30 minutes; a first
  meeting is trust on first use (on a network that blocks TLS then, the key
  goes plain, as before TLS). The handshake comes first: the request, and the
  key in it, goes only once the certificate is the one kept or has just been
  kept (another thread that kept one meanwhile is compared with); a handshake
  that fails while another thread meets the server over TLS gives no plain
  HTTP either. Only ECDHE-ECDSA with AES-GCM or ChaCha20-Poly1305, no
  renegotiation; no random numbers for the handshake is never a reason for
  plain HTTP. A whole request has 60 s (the radio until its stream starts),
  besides the 5 s (radio 10 s) without a byte. `servers.txt` is read when
  `netplay.ini` is, and written outside the lock the session thread takes;
  a write that fails leaves the old file. A `server_pin=` that is not a
  fingerprint takes nothing (its owner thinks the server is pinned, so never
  trust on first use in its place) and the OSD says "Netplay: server_pin= in
  netplay.ini is not a fingerprint". The server's address is looked up at
  most every 5 minutes (again after a failed connect). **The REG and BYE** to
  a server known over TLS carry `h1:` (the key field above) instead of the
  key, built again as soon as it becomes known; to a server not yet known the
  session first meets it over TLS (a HEAD of `/` with no key, in its own
  thread, again every 200 ms while nothing answers, 10 s in all) and the first
  REG waits until that meeting is over (at most 15 s, for a lookup that
  hangs), so not even the first one carries the key in clear; it goes with
  the key only to a server that answered without TLS or did not answer. A
  member's ticket goes in such a REG only as `t2` (Members, H2c) when the
  server's hello said `t2`; to an older server, as `t=` as before.

**Limits per address and card** (`server/limits.go`, ROADMAP 6H). An address
is an IPv4 address or an IPv6 address's /64. Every table has a size: when it
is full the entries that no longer count go first, then the oldest, never all
at once.
- **Wrong keys:** 10 different wrong players' keys within 10 minutes from an
  address lock it out of HTTP for 10 minutes (429 "too many wrong keys from
  your address"); a locked address is not even asked for its key, so the key
  cannot be guessed faster than 10 tries in 10 minutes. The same wrong key
  again (a MiSTer with an old key) counts once. Only HTTP counts (TCP: its
  address is real); a wrong key over UDP gets `ERR wrong key` and locks
  nothing out, since a UDP source can be forged and a lockout could be aimed
  at someone else (a weak key is the server owner's risk: the generated key
  has 72 bits). This computer and the home network (loopback, private
  addresses) are never locked out. The log says it once per address.
- **Rooms:** an address hosts at most 8 rooms at once, ao486's switch rooms
  too (`ERR too many rooms from your address`).
- **Requests:** a player's HTTP request body is at most 64 KB.
- **Votes** (`/bsx/vote`: answers, the board, the boss fight's commands): one
  a second per member card, or per address without one (MiSTers behind one
  router do not hold each other back).
- **Scores** (`/score`): one a second and 120 an hour per card or address; a
  game's `maxrate=` (points a second, optional in its description; Main
  ignores it) refuses a score more than that above the player's last one of
  the game for the time between (plus 5 s). Player texts are fixed phrases
  only (the board) and cleaned names.

### UDP protocol (version 1)

All integers little-endian. Every packet starts with
`magic u32 = 0x31504E4E ("NNP1")`, `type u8`, `session u8`.

| Type | Name | Contents |
| --- | --- | --- |
| 1 | HELLO | `version u8` (=1), `core_build[16]`, `rom_md5[16]`, `sav_md5[16]` (zeros if none), `settings u32`, `delay u8` |
| 2 | HELLO_ACK | the same fields + `accept u8`, `reason u8` |
| 3 | START | — (no data; an INPUT packet also counts as START) |
| 4 | INPUT | `first_frame u32`, `count u8` (≤ 16), `joy[count]` — redundant history |
| 5 | CRC | `frame u32`, `crc u32` |
| 6 | BYE | `reason u8` |

- Every INPUT packet carries the latest up to 16 local samples, so an occasional
  lost packet needs no resend. The latest window is sent again every 15 ms even
  without new frames — otherwise two stalled machines could wait for each other
  forever after a network outage.
- No traffic from the peer for 5 s during play → "connection lost", both cores
  go back to local play (CTRL=0). While waiting for START the limit is 30 s.
- A CRC from the peer is accepted already while waiting for START (the peer may
  start first).
- `settings` is a bitmask of the OSD options that matter for determinism
  (system type, RAM clear, PPU reset, extra sprites, mask edges, overscan, debug
  dots). Cheats are not included: the core forces cheats off during netplay,
  and the OSD option is hidden (left at On) when the game has no cheat file.
  A difference → `accept=0`. Read when the ROM is loaded.
- **The join takes the host's settings** (ROADMAP 6N, part 2):
  - The HELLO_ACK of a refusal carries the host's own `settings` (older hosts' too).
  - When the host refuses with `REJ_SETTINGS` and every difference is something the OSD sets, the join takes them: NES and SNES all their settings, Game Boy 2P all but the games' extensions (the files' own). Its session ends with "Netplay: taking the host's settings", and Main's main thread sets those OSD options, as if picked there (they stay).
  - The same game's session then starts again: a new load seq with the same mode, room and files, on the same UDP socket, so the place in the server's room and the host's direct path stay. Its ROM reload brings the settings into the core.
  - `netplay.log` gets "Netplay: took the host's setting [72:70] = 0 (was 1)" per option, since the OSD's next messages can push the message out.
  - Once per game loaded: refused again, the join says "Netplay: host refused: Different core settings" and leaves the room.
  - Neo Geo (its ROM set and BIOS), Game Boy 2P's boot ROM and extensions, and arcade (the host's DIP switches already) are refused as before.
- The host picks `session` (random, ≠ 0) and `delay`; the join takes them over.

### Recordings (`.npr`)

Little endian: `"NPR2"`, `rom_md5[16]`, `delay u8`, `u32 frames`, `joy[frames]`,
`u32 crcs`, `crc[crcs]`. Replay uses the recording's delay, not the ini file's.
Every OSD message from netplay is also written, with the time, to
`/media/fat/netplay/netplay.log` (for automatic tests).
Without `file=` every game gets its own file: `/media/fat/netplay/<ROM file name
without extension>.npr`, so replay finds the recording of the game being loaded.
The recording is saved when the session ends, on a core change and when a new
ROM is loaded, but only if it has frames: a session refused at the start does not
overwrite the last file, and the OSD shows the reason.

## 8. Determinism (requirements)

Must be the same on both sides, checked in HELLO:
the same core build, ROM md5, `.sav` md5 (or no file on both sides), system type
(NTSC or PAL), RAM Clear = `$00` or `$FF` (not No, not Random), PPU Reset
Behavior, Extra Sprites, Mask Edges. The core itself blocks savestate loading,
cheats and the OSD pause while netplay is active.

## 9. Acceptance tests

| # | Test | Where | Passes when |
| --- | --- | --- | --- |
| T1 | `make -C sim lint` | x86 | Verilator lint without warnings on `netplay.sv`, `ddram.sv` |
| T2 | `make -C sim test` | x86 | the testbench prints `PASS` (gate, mux, rings, tag tearing, underrun, CRC) |
| T3 | `make -C Main_MiSTer/support/netplay/test` | x86 | engine tests `PASS`, and host + join over real UDP (`PASS udp`, also through a server: `BSX_SERVER=`, by default the workspace's `server/build`; with `NP_MEMBERS=required` a closed server where both play with their cards, skipped against a server without them; against a server with TLS each side keeps its fingerprint and no REG carries the key or a member's ticket in clear); the join with other settings takes the host's (`NP_JOIN_STATUS`: NES, SNES and Game Boy 2P direct, NES and SNES through the server with the direct path kept) and one whose setting does not stick gives up once (`NP_JOIN_STUCK`); `test_tls` against real servers (the fingerprint kept the first time, the radio's stream over TLS, kept over a restart, another certificate refused with no plain HTTP and said once, `server_pin=` with spaces, a bad one, a server without TLS plain and not kept, never plain for one met over TLS, `h1` and `t2` against vectors) |
| T3v | `test_version_note` (in T3; built with `NETPLAY_VERSION="v0.8"`) | x86 | the notices of SPEC 7 Version: none for the same release or a "dev" MiSTer or no answer; modified build, older (404), versions differ, and "does not say its version" for another answer or a version with other characters or over 16; the `MiSTer_online` notice (1.2) on a fake card: none for the same binary, none without `MiSTer_online` or when another binary runs, the notice for another binary of the same or another size |
| T3f | `make -C Main_MiSTer/support/netplay/test/fuzz && run_all.sh 600` (clang, libFuzzer with ASan and UBSan; `run_long.sh 1800` for libxmp and dr_mp3, four workers each) | x86 | `no crashes`: the netplay packets (`decode`), the town's `/bsx` answers (broadcast, room index, clock), a program's manifest, a score description, MP3 frames and modules as the radio plays them (2026-11-29: 10 min each, then 30 min for the two decoders) |
| T3u | `python3 -I tools/test_update_db.py releases/<version>/netplay-kit.zip <version>` (MiSTer Downloader's own source, `Downloader_MiSTer` `5d07713`, on a fake SD card; the release's database built by `make_update_assets.py` for a fake `http://netplay-update.test/` reached through `HTTP_PROXY`, since downloader refuses local addresses) | x86 | the kit's drop-in points at the latest release's database; every kit file installed with its MD5; a next release (new `MiSTer_online`, a NES core of a later date): the new files in, the older NES core gone; without the drop-in nothing changes; `MiSTer`, `MiSTer.ini` and `netplay.ini` as they were throughout |
| T3s | `go test -run 'TestUpdate|TestAdminUpdates' ./server` | x86 | a fake release: a newer signed one found and installed (the old file kept as `.old`, the restart after the page's answer); another key, a manifest changed after signing, a bad entry, a file not as the manifest says, one whose `-version` is not that release, an older or the same version, no file for the platform: nothing installed; the ports tried again after a restart; off under Features: no section |
| T4 | Quartus build | Windows/Linux with Quartus | exit code 0, no negative slack |
| T5 | Replay determinism | 1 MiSTer | `mode=record` ≥ 36000 frames, then `mode=replay`: the OSD shows "replay OK", on NROM, MMC1, MMC3 and MMC5 games. `tools/npr.py diff` compares two recordings |
| T6 | LAN lockstep | 2 MiSTers | 30 min without a CRC mismatch |
| T7 | Network faults | 2 MiSTers + netem | 30 min, 2 % loss, 30±10 ms, without a desync; an unplugged peer → error message, no lock-up |

## 10. SNES (v2, released in v0.2)

Status: built (Quartus `TIMING OK`, seed 9) against SNES_MiSTer `4c2b746`, with
Main_MiSTer patches 0013-0016 and the server's per-core folders. Tested in
simulation of the whole core (T2s, two machines with `snes_sim --netplay`, a game
after another one with `--dirty`), in T3, and on hardware: T5s PASS (LoROM, HiROM,
SA-1, GSU2, DSP-1) and two MiSTers (a DE10-Nano and a MiSTer Pi) over the
internet through the server. Known: after jumping straight from one netplay core
to the other (without a reboot from the menu) a session may not reload the ROM;
the README tells players to reboot first. Not yet investigated.
Sections 2–9 apply to SNES as well, except where this section says otherwise.
NES keeps protocol version 1 unchanged (Mesen crossplay depends on it).

### 10.1 Freeze instead of pause

The SNES core has no pause. Netplay **stops the emulated machine's clock**:
`SNES.sv` feeds `main` (CPU, PPU, DSP, SMP, all coprocessors), the joypad ports,
the block RAMs and the registers between them (`READ_PULSE`,
`VRAM_OE_N_DELAYED`) from `clk_emu`, which is `clk_sys` through Cyclone V's
glitch-free clock gate (`ALTCLKCTRL`, `ena` latched on the falling edge).
`FREEZE=1` removes rising edges of `clk_emu`; nothing else changes. The SDRAM
controller, video output, HPS interface and netplay module stay on `clk_sys`.

Clock structure (timing, T4): `clk_emu` comes from its own PLL output
(`outclk_3`, identical to `clk_sys`'s `outclk_2`), so the gate gets the same
short path from the PLL as `clk_sys`'s buffer and the two trees line up
(gating `clk_sys` itself left ~0.9 ns skew and failed setup and hold on the
crossings to `clk_mem`). The savestate channel crosses between `main` and
`ddram` through registers on `clk_sys`, with `req`/`ack` one clock later than
the data; `SNES.sdc` gives those data paths more than one clock and no hold
on the way in. Upstream's `sdram rbuf -> din` path (SDRAM read data through
`main` into write data) is a real single `clk_mem` path (DMA from ROM to WRAM
through the `dout0` bypass), so it keeps its one clock; `rbuf` sits in the IO
cell, and the fitter alone gets 1 ns less on it so the data mux stays near the
pins. `SNES.qsf` fixes the fitter `SEED` at 9.

Why not clock enables: the core's own `ENABLE` input (tied to 1) is not
bit-exact (the CPU's clock enables keep running at the DMA rate, `CPU.vhd`
~321), and holding only the clock-enable generators is not enough either.
Many registers update on every clock, for example the NMI flag and
`P65_NMI_N` (`CPU.vhd` ~598, ~633). During a freeze they take their next value
early, and the CPU then sees NMI one cycle too soon (found in simulation,
`sim/`: one byte of WRAM differed). The requirement is that **no register and
no RAM of the emulated machine changes during a freeze**. Only a stopped
clock gives that for every coprocessor without patching hundreds of processes.

- **Requirement (normative):** a run with any number of freezes of any length
  gives bit-identical outputs of the core on every emulated cycle, compared with
  a run without freezes. Proven in simulation of the whole core (T2s below,
  `snes_sim --compare`).
- SDRAM refresh continues during a freeze through a new `sdram.sv` input
  `rfs_req` (edges of `RESET_REFRESH`, about every 4 `clk_sys`), starting 32
  `clk_sys` after the freeze begins (a read in flight completes first) and
  ending 32 `clk_sys` before it ends. It only refreshes, from the controller's
  idle state, in the clocked logic: `rd0` (= `~ROM_OE_N`, frozen) makes no edge,
  so no read is issued, the latched address stays, and the first access after
  the freeze behaves as without one. Kept out of the combinational path from
  the CPU's address to the SDRAM command, which is timing-critical. (Not
  modelled in `sim/`, which treats SDRAM as ideal memory.)
- **Video:** the PPU's sync stops with the clock. `HDMI_FREEZE` is the freeze:
  the framework's `video_freezer` keeps sync going (learnt from the frames
  before) and the scaler stops writing its frame buffer, so HDMI shows the last
  picture. The freeze ends as soon as the input is there, at any raster
  position, as the framework allows for a pause; a stall costs only the wait.
  Analog video is black during a freeze.
- Outside netplay `FREEZE=0` and the core behaves as upstream (shown in
  simulation: identical per-frame hashes with the gate in place).

### 10.2 Frame tick and input

- **Frame tick** = main's `VBLANKn` falling (the PPU's start of VBlank, after
  line 224, or 239 with overscan), seen in emulated time: `rtl/netplay.sv` updates
  its copies of emulated signals only when `emu_en` (the gate's `enaout`) is 1,
  which makes them behave like `clk_emu` registers. Frame k starts on the first
  emulated edge after the tick; on that edge INPUT[k] is applied, LOCAL[k] and
  CRC[k-1] are posted.
- **Freeze at the tick:** if INPUT[k] is not in hand when the tick is seen,
  `freeze` goes high in the same `clk_sys` cycle and the gate removes that
  edge, so the machine waits exactly before frame k. There is no underrun
  error on SNES. `ERROR` holds the freeze.
- **Input** is 12 bits per player, `joy0[11:0]` as the framework delivers it
  (`J1` line of `CONF_STR`): bit 0 Right, 1 Left, 2 Down, 3 Up, 4 A, 5 B, 6 X,
  7 Y, 8 L, 9 R, 10 Select, 11 Start. Bit 12 (the savestate button) is never
  sent. Netplay switches
  the `JOYSTICK1` inputs of `ioport port1/port2` only at the tick and holds them
  constant until the next one.
- **Ticks count only after reset:** after PRIME the core leaves reset at the
  PPU's next `HVCNT_ATZERO`, up to two frames later, while the PPU's counters
  and VBlank keep running. `rtl/netplay.sv` counts ticks only while `RESET_N`
  (`machine_run`) is 1; `RESET_N` rises on that emulated event, so frame 0
  starts at the same emulated moment on both sides. (Found by review; `snes_sim
  --netplay` starts the two sides up to 2.5 frames apart and fails without it.)
- While netplay is active: multitap, mouse, lightgun, Miracle piano, SNI (also
  its SDRAM/BSRAM access), `raw_serial` (SNAC), cheats/Game Genie, savestates,
  turbo and GSU turbo are off; OSD reset and *Load Backup RAM* are ignored. Any
  download (game, SPC, MSU data, savestate file) during PRIME/RUN gives `RELOAD`.
  In `ERROR` the machine stays frozen except while a ROM loads.
- Refused (non-deterministic, they depend on wall-clock time or HPS streaming):
  MSU-1, S-RTC, SPC7110 with RTC, BS-X, Satellaview, the competition carts
  (Campus Challenge '92, PowerFest '94: their timers run on wall-clock time),
  and the SPC player.
- The DSP's register RAM is written to zero while `RST_N` is low (a ROM load
  resets the core): upstream kept the last game's registers, the SPC driver
  reads them, and CPU/SMP timing then differed between a MiSTer that ran other
  games and one freshly loaded (Contra III desynced). `snes_sim --dirty` with
  `DIRTY_COMPARE` checks a game after another one against a fresh machine.
- Risk, not verified: RAMs inside `main` that the ROM load does not clear
  (SA-1 I-RAM, GSU cache, DSPn data RAM, OAM) start with whatever the last game
  left. Both sides load the same ROM after a core load, but a game that reads
  them before writing could differ after different histories. T5s/T6s on
  hardware with SA-1/GSU games must cover it.

### 10.3 Mailbox

As section 4, with these differences:

- Base **`0x3FC00000`** (SNES savestates use `0x3F800000`–`0x3FBFFFFF`, MSU-1
  data up to `0x3F7FFFFF`). Reached through a new channel 3 in `rtl/ddram.sv`:
  single 64-bit words, toggle handshake (the controller runs on `clk_mem`), no
  read cache (channels 1 and 2 cache two words, which would hide the HPS's
  writes), read data taken even when `DDRAM_BUSY` is high in the same cycle.
- `MAGIC` = `"SNESNP01"`.
- `LOCAL`: `hi = lo = {f[11:0], sess[7:0], joy[11:0]}`.
- `INPUT`: `hi = {f[11:0], sess[7:0], p2[11:0]}`, `lo = {f[11:0], sess[7:0], p1[11:0]}`.
  The 12-bit frame tag is enough: the rings have 256 slots.
- `CRC`: as NES, a CRC-32 of the frame's pixels (RGB at the emulated dot
  enable), seeded with the frame's input.

### 10.4 HPS, protocol and server

- One Main_MiSTer for both cores: the core name selects NES or SNES, and only a
  core with the OSD option `Netplay` (`[89:88]`, `[59:58]`, Game Boy 2P `[47:46]`)
  counts, so the upstream cores stay out of netplay (T3: `NP_PLAIN`) (file
  extensions `.sfc`/`.smc`, `saves/SNES/`, the SNES OSD bits for `settings`).
- OSD *Netplay: netplay.ini/Off/Host/Join* is `O[59:58]` in the SNES core.
  `settings` for HELLO: Video Region `[15:14]`, ROM Header `[3:1]`, Pseudo
  Transparency `[16]`, Audio Clock `[30]`, Initial WRAM `[22:21]` and ARAM
  `[45:44]` (any pattern: each is fixed), SuperFX FastROM `[46]`, Sufami swap `[31]`.
  Turbo, SuperFX turbo, cheats, savestates, multitap, mouse, Super Scope,
  Miracle piano, SNAC and swapped joysticks are forced off by the core.
- UDP: for SNES the protocol version is 2: HELLO has a `system u8` (1 = SNES)
  right after `version`, and every input sample in INPUT is a `u16` (12 bits
  used). NES packets stay version 1, byte for byte. A peer of the other
  console is refused with "another console" (`REJ_OTHER_SYSTEM`, 12), sent in the
  peer's own format so a version 1 peer (an older build, Mesen) can read it (it
  shows a generic "Rejected" if it does not know code 12); a game that needs MSU-1, BS-X, a real-time clock (S-RTC, SPC7110 with RTC) or the
  competition carts' timers with `REJ_CHIP` (11). Checked when the ROM is loaded:
  a `.bs` file, a `<rom>.msu` next to it, the ROM type from `snes_get_header()`.
- The mailbox is mapped at `0x3FC00000`; `MAGIC` is "SNESNP01".
- Recordings: `NPR3` = `"NPR3"`, rom md5[16], u8 delay, u8 system (1),
  u32 frames, u16 joy[frames], u32 crcs, crc[crcs]. NES keeps `NPR2`.
- Server: one lobby for both systems. `/roms` and `/rom` take `&core=`:
  `roms/<core>/`, for NES also `roms/` itself (and without `core`, as older
  clients and Mesen ask). Rooms already carry the core; a MiSTer lists only
  rooms of the loaded core. SNES games up to 8 MB, the server reads up to 16 MB.
- Lobby on the MiSTer: game files `.sfc`/`.smc` (up to 16 MB), room files
  `<game>.sfc` (or the extension of the copy found), `.sav` under
  `saves/<core>/`.

### 10.5 Tests (SNES)

| # | Test | Passes when |
| --- | --- | --- |
| T2s | Whole SNES core in Verilator (VHDL through GHDL, `make -C SNES_MiSTer/sim`), a real ROM; `snes_sim --compare SEED` runs a frozen and an unfrozen machine side by side | no output differs on any emulated cycle for ≥ 200 frames with random freezes, on LoROM, HiROM, SA-1 and GSU games; also identical per-frame hashes (video, audio, WRAM, VRAM, ARAM) with and without the gate |
| T2n | The SNES netplay module with the real core: `snes_sim ROM --netplay SEED [--delay D] [--latency CYCLES]`, two machines, a fake HPS each, a network with random latency, the sides starting up to 2.5 frames apart | `PASS netplay`: the same CRC for every frame and the same WRAM at the end, also with stalls |
| T3 | as section 9: engine tests with SNES (words, wide packets, HELLO v2, a lossy SNES session, SNES vs NES refused, settings), and `NP_SYSTEM=snes` UDP runs: direct, OSD, server, server Join same game, server `.sav` | `PASS` |
| T4 | Quartus build of the SNES core | `TIMING OK` |
| T5s | Replay on one MiSTer, ≥ 36000 frames | "replay OK" on LoROM, HiROM, SA-1 and GSU games |
| T6s | Two MiSTers through the lobby | 30 min without a CRC mismatch |

## 11. Game Boy 2P (v3, in progress: the core (T2g, T2n, T4), Main_MiSTer and the server (T3) done; hardware (T5g, T6g) open)

**Goal:** two MiSTers play a Game Boy link-cable game, one player per board,
with the same lockstep as NES and SNES. Base: the split-screen core
Gameboy2PUW_MiSTer by pomstazlesa (branch `Gameboy2P`, `83e167f`, 2025-10-05,
GPL like the MiSTer-devel Game Boy core it forks), a new upstream
`Gameboy2P_MiSTer/` on branch `netplay` with its commits in
`patches/Gameboy2P_MiSTer/`. Release file `_Netplay/_Cores/GAMEBOY2P_netplay_<date>.rbf` (section 1.1); the
core's name stays `GAMEBOY2P` (games and saves in `GAMEBOY2P/`). Needs the
SDRAM board, as the original.

**Why this core:** it has two complete Game Boys (`gb1`/`gb2`, each with its own
cart, cart RAM and speed control) in one FPGA and a link cable *inside* it
(`ser1_*` ↔ `ser2_*`, the user port is not used). Every MiSTer runs both
Game Boys; the host's controller drives `gb1`, the join's `gb2`. The network
only carries input, so the link cable's timing (a byte about every 1 ms at
8 kHz) never meets the network's latency. A link cable over UDP between two
one-player cores would need a round trip per byte and is not done.

**Phases:**
- **11.A** (v3): lockstep for one or two ROMs; the `.sav` as on NES (the same
  file or none on both sides).
- **11.B** (later): each player brings their own save (section 11.6).

**Out of scope:** more than two players (the core has two Game Boys; four
would need four cores, about 720 KB of block RAM against the DE10-Nano's
~700 KB, more SDRAM ports and the 4-player adapter DMG-07), spectators,
MegaDuck (refused: `REJ_SYSTEM` for System = MegaDuck or a `.bin` game), Super Game Boy (not in the core), a real
link cable on the user port.

### 11.1 One clock for both Game Boys

Today each Game Boy has its own `speedcontrol`. It skips clock enables while
that core's ROM read waits for the SDRAM (`romread`/`romack`), and `clkdiv`
is not reset. So the two cores drift against each other by a number of
`clk_sys` that depends on the SDRAM's refresh phase. The internal link
samples the other core's serial clock on its own `ce`, so the drift is
visible to the games. Without netplay it does no harm. With netplay the
drift differs between the two MiSTers (and after every stall), which gives a
desync.

- **Requirement (normative):** both Game Boys get the *same* `ce`, `ce_n` and
  `ce_2x` on every `clk_sys`. One `speedcontrol` drives both: it waits
  (`WAITRAM`) while a ROM read of *either* core is not acknowledged. After
  reset falls it gives no enable until its divider reaches its own `ce`
  phase, so the first enable after reset is always a `ce`; the divider is
  never restarted, so its phase mod 4 (and `ce_2x`) stays locked to the SDRAM
  controller's free-running divider as upstream (`rtl/speedcontrol_shared.sv`).
  A restart at reset fall put the ROM reads at a random SDRAM phase on every
  reset: the core ran slower than real time and the sound was bad, differently
  after every load (found on hardware).
- **SDRAM:** the controller (`rtl/sdram.sv`) serves one read per cycle, port
  1 first. On one clock enable the two Game Boys of one game read the same
  word at the same time, so port 2 takes port 1's data (the word it read last,
  or the read it starts in the same cycle) instead of a read of its own a cycle
  later; a write (ROM download) forgets the last addresses. Measured in record
  mode on hardware: 59.06 frames/s without this (bad sound), 59.66 with it,
  59.70 with upstream's per-core speed control. Two different games still
  collide more often. "Sync Video" (`pausevideo`, `O[5]`) is forced off while
  netplay is active.
- **Freeze:** netplay stops the machine with one more input to that
  `speedcontrol`, `hold`, which skips enables exactly like `WAITRAM` (no
  `ce`, `ce_n` or `ce_2x` while it is 1). The SDRAM, `lcd.v`, the video output
  and the HPS interface keep running. `lcd.v` double-buffers, so HDMI and
  analog video show the last picture during a freeze, with no blackout and no
  repeated frame beyond the wait.
- **Proof (normative):** a run with any number of freezes of any length gives
  bit-identical outputs of both cores on every emulated `ce`, compared with a
  run without freezes and with different SDRAM latencies (T2g). If skipping
  enables is not bit-exact (logic on `clk_sys` between enables, as found in the
  SNES core), the freeze becomes a gated clock as in 10.1, and the
  requirement stays the same.

### 11.2 Frame tick and input

- **Frame tick** = every 70224th `ce` after reset (one Game Boy frame at
  single speed: 154 lines × 456 dots; the shared enable runs in both speeds).
  It is not the LCD's vsync: a game may turn the LCD off, and the two cores
  have one each. Frame 0 starts at the first `ce` after `hold_reset` falls.
  Frame k starts at tick k. The tick, `LOCAL[k]`, `CRC[k-1]` and the input
  switch happen on that `ce`. Once the last `ce` of frame k-1 has passed,
  `hold` is 1 as long as `INPUT[k]` is missing, so no `ce`, `ce_n` or `ce_2x`
  follows until it is there: the machine waits exactly at the frame
  boundary; no underrun error (as SNES).
- **Input:** 8 bits per player, `joystick_N[7:0]` as the framework delivers it
  (`J1,A,B,Select,Start`): bit 0 Right, 1 Left, 2 Down, 3 Up, 4 A, 5 B,
  6 Select, 7 Start. `joy1_*` (gb1) take player 1, `joy2_*` (gb2) player 2.
  Both are switched only at the tick.
- **Reset:** `hold_reset` is ORed into `reset` (both cores, both carts, the
  speed control). The RAMs are not part of the upstream reset, so
  while netplay is active `gb2p_machine` clears them once when reset rises
  (the `rtc_clr` pulse of the RTC bullet below starts it): 2^17 `clk_sys`
  writing 0 through the savestate port of WRAM, HRAM, VRAM, OAM (both Game
  Boys) and the cart RAM (both carts); savestates are not used in this core.
  The clear's cart RAM writes are masked from `sav_pending` (no autosave of
  them). The ROM download and the `.sav` load of the session's reload come
  after it, so a MiSTer that ran other games before starts like a fresh one
  (the DSP-register lesson from 10.2). `sim --dirty` checks it as on SNES;
  it found the gap with Tennis (reads RAM before writing it), not with
  Tetris.
- While netplay is active: OSD reset, the user button, *Reload Backup RAM*
  (`R9`) and *Sync Video* are ignored; *Save Backup RAM* and autosave still
  write the file. Rumble only drives the local pad. A game download during
  PRIME/RUN gives `RELOAD`. The core has no cheats, savestates, OSD pause or
  fast forward, so nothing else needs to be turned off.
- **RTC:** the README says no RTC, but `gb1`'s cart (MBC3, HuC3, TAMA) runs
  one: it starts from the HPS's `TIMESTAMP` (wall-clock time) and counts a
  32768 Hz enable made from `clk_sys`, which keeps running during a freeze.
  While netplay is active the enable counts emulated cycles instead (every
  128th `ce`, `gb2p_machine` input `rtc_emu`) and `RTC_time` is the host's
  value, sent in HELLO, on both sides. `gb2`'s cart gets the same `RTC_time`
  and enable (only `gb1`'s saves its timestamp).
- **RTC start state:** the RTC registers of MBC3, HuC3 and TAMA are not part of
  the reset upstream, so a clock a game set before the session (and its
  sub-second phase) would carry over. While netplay is active they are
  cleared once when reset rises (`rtc_clr`, in both carts: sub-seconds,
  seconds, minutes, hours, days, flags, latched copies, the pending catch-up);
  a `.sav` loaded during that reset then sets them as usual. The catch-up of
  the time since the `.sav` was written (`diffSeconds`, MBC3 and HuC3) counts
  one second per emulated `ce` instead of per `clk_sys`, so it ends at the
  same emulated moment on both sides. Checked by `npsim/make_rtctest.py`
  (T2n with `--dirty rtcdirty.gb`).

### 11.3 Mailbox

As section 4, with these differences:

- The core does not use DDR3 (`DDRAM_*` were tied off), so a one-channel
  controller, `rtl/np_ddram.sv`, serves only the mailbox: single 64-bit
  words, toggle handshake, no read cache, read data taken even when
  `DDRAM_BUSY` is high. The module is `rtl/netplay.sv`, reset by `~pll_locked`.
- Base **`0x3C000000`** (as NES; a core uses one mailbox at a time and
  `MAGIC` tells them apart), `MAGIC` = `"GB2PNP01"`.
- `LOCAL`, `INPUT` and `CRC` words exactly as section 4 (8-bit input,
  16-bit frame tag).
- `CTRL[2]` = 1 on the join (it plays `gb2`). The module latches it when it
  arms; while netplay is active only the local pad rumbles, with the rumble
  of the Game Boy it plays (`gb1` on the host, `gb2` on the join), and the
  second pad not at all.
- **CRC** of frame k: CRC-32 as section 5, seeded with `p1` and `p2`, then fed
  on every emulated `ce` with `gb1`'s pixel (`lcd1_data`, 15 bits, low byte
  first) when `lcd1_clkena`, then `gb2`'s when `lcd2_clkena`, then with
  `{4'b0, ser2_data_out, ser2_clk_out, ser1_data_out, ser1_clk_out}` when
  those four link lines differ from their value at the previous `ce`. The
  link lines cover frames with both LCDs off. Unlike NES and SNES, frame 0 is
  hashed too: after reset everything starts at the first `ce`.

### 11.4 Loading one or two ROMs

The core loads two different games in two steps: a game loaded with *Rom for
second GB* (`O[6]`) Off goes into both Game Boys; one loaded with it On goes
only into `gb2`. Both reset on every game load.

- Main_MiSTer tracks the pair: a load (index 1) with `O[6]` Off sets ROM 1 =
  ROM 2 = that file, one with `O[6]` On sets ROM 2. Every game load starts or
  restarts the session with the current pair, as on NES. A load with `O[6]`
  On before any game 1 starts no session ("load game 1 with Rom for second GB
  Off").
- The session's reload does the same: first `UIO_TIMESTAMP` with the
  session's `rtc_time` (11.2), then ROM 1 with `O[6]` Off, then ROM 2 with
  `O[6]` On if it is another file. Main sets `O[6]` itself
  (`user_io_status_set`) and restores the player's setting afterwards. The
  `.sav` mounted is the one of the last loaded game, as the core does without
  netplay: with two games ROM 1 is sent without one, ROM 2 with it.
- Boot ROMs (OSD indexes 4, 5, 6, or `boot*.rom` at core load, index 0 with
  any extension bits): `boot_md5` in HELLO is the md5 over `{index u8,
  md5[16]}` of each loaded boot file, in order of the index byte, the last
  file per index; zeros when none was loaded since the core. This includes the
  boot ROMs Main reloads from `GAMEBOY2P.f4`–`.f6` when the core loads (before
  `netplay_start()`). A boot ROM loaded while a session exists starts the
  session again with the current pair. They change the boot and the fast-boot
  choice.

### 11.5 HPS, protocol and server

- `System` gets `SYS_GB2P = 2`, chosen by the core name `GAMEBOY2P`. Games
  `.gb`/`.gbc` up to 8 MB, saves under `saves/GAMEBOY2P/`. OSD *Netplay:
  netplay.ini/Off/Host/Join* is `O[47:46]` (free in the core's status map).
- UDP **version 3** for GB2P: as version 2 (a `system u8` = 2 after `version`,
  input samples `u16`, 8 bits used), and HELLO and HELLO_ACK carry, right after
  `sav_md5` and before `settings`: `rom2_md5[16]` (the same as `rom_md5` for one
  game), `boot_md5[16]` (11.4) and `rtc_time u32` (the sender's local time as
  Unix seconds, as Main sends `TIMESTAMP` at core load). Both sides use the
  host's `rtc_time` from HELLO_ACK. A different `rom2_md5` gives `REJ_ROM`, a
  different `boot_md5` `REJ_SETTINGS`. NES (v1) and SNES (v2) packets are
  unchanged. A peer of another console gets `REJ_OTHER_SYSTEM`, in the HELLO
  version the peer sent (1, 2 or 3), so older builds can read it. `CTRL[2]`
  is written by the join on every CTRL write while enabled.
- `settings` for HELLO: System `[15:14]`, Mapper `[41:39]`, Extra sprites
  `[44]`, GBC/GBA mode `[37]`, Fast boot `[42]`, Audio mode `[43]`, Dupe save to
  GB 2 `[11]`, and the extension number of game 1 and game 2 (bits 7:6 of the
  index byte: `.gbc` 0, `.gb` 1, `.bin` 2), because with System Auto the
  extension of the game loaded last picks GBC or DMG mode. Video and audio output options (palette, colors, inversion,
  scale, audio select, separator line, *Show*) and rumble are local.
- **Own Game Boy (local options):** *Show* `O[24]` = *Both screens* or *My
  screen*: the Game Boy this MiSTer plays (`gb2` on a join while netplay is
  active, `gb1` otherwise) as a 160x144 picture (aspect 10:9) in the middle
  of the 320-pixel line, 80 blank pixels on each side as upstream's SGB
  border; the pixel rate and line length do not change, only the visible
  width, so Main sees a new size and takes the new aspect ratio. Full
  height at 10:9 is the largest picture without losing lines or distorting
  it, so there is no zoom.
  *Audioselect* `O[17:16]` is *Own GB*, *Other GB*, *Mixed*, *Split own=L*,
  with "own" the same Game Boy, so the default plays the player's own sound.
  Without netplay both behave as upstream (GB 1 = own).
- Recordings: `NPR3` with system 2, and `rom2_md5[16]` and `rtc_time u32` after
  the system byte; a replay starts the cart RTC at the recorded `rtc_time`.
- **Server:** the core field in REG is `GB2P`; games in `roms/GB/` (`.gb`,
  `.gbc`, up to 8 MB). A room has one md5 for one game. For two games, `md5`
  is `rom_md5` + `rom2_md5` (64 hex digits) and the game name is
  `<game 1> + <game 2>` (up to 170 characters for `GB2P`, 80 for the others);
  GB2P game names keep the file extension, so a join's room files get the
  host's (GBC or DMG mode, above); a join without a room matches on both. On the MiSTer
  the room folder holds both files (named from the game name, split at its
  last ` + `), and loading either one joins the room, also with *Rom for
  second GB* On. Main then loads the
  pair itself (11.4); the `.sav` is that of game 2 (the last loaded). A
  64-digit md5 is accepted only with the core `GB2P`. The status page has a
  Game Boy 2P library (`roms/GB`).

### 11.6 Own saves (11.B, later)

The point of trading and battling (Pokémon and similar) is that each player
plays with their own save, and in lockstep both MiSTers need the same one.

- Each player's own save is the single-player `saves/GAMEBOY/<game>.sav` of
  the normal Game Boy core (at most 128 KB), or none.
- After HELLO the two sides exchange their saves in new packets `SAVE_DATA`
  (`offset u32`, `total u32`, up to 1024 bytes, also through the server's
  relay) and `SAVE_ACK`, checked against an md5 in HELLO. Each MiSTer builds
  the same 256 KB image {host's save, join's save} (the core's layout:
  `sd_lba[8]` selects the half) in RAM and mounts it instead of
  `saves/GAMEBOY2P/<game>.sav`.
- When the session ends without a desync, each side writes only *its own*
  half back to its own file, after a copy to `<game>.sav.bak`. The other
  player's half is never written to disk.

### 11.7 Tests (Game Boy 2P)

| # | Test | Passes when |
| --- | --- | --- |
| T2g | Both Game Boys in Verilator (VHDL through GHDL as for SNES), real ROMs; a frozen and an unfrozen machine side by side, the SDRAM model with random latency on both | no output of either core differs on any emulated `ce` for ≥ 600 frames, on a DMG game, a GBC game in double speed and Tetris in a two-player match (link every frame) |
| T2n | The netplay module with the real core, two machines, a fake HPS each, random network latency, sides starting at different times | `PASS netplay` (the same CRC every frame) |
| T3 | Engine tests (HELLO v3, two ROMs, boot md5, settings, GB2P vs NES/SNES refused) and `NP_SYSTEM=gb2p` UDP runs (direct, server, server with two games) | `PASS` |
| T4 | Quartus build of the GB2P core | `TIMING OK` |
| T5g | Replay on one MiSTer, ≥ 36000 frames | "replay OK" on Tetris (2P), Dr. Mario (2P) and a GBC link game |
| T6g | Two MiSTers through the lobby | 30 min of a two-player match without a CRC mismatch |
| T7g | 11.B: own saves | after a trade both `.sav` files hold the traded result, each only its own half changed |

## 12. Arcade (v4, in progress: Main_MiSTer and the server (T3), the core (T2a, T4) done; hardware (T5a, T6a) open)

Netplay for arcade cores, starting with Bubble Bobble. The protocol, the server
and the lockstep model are the same as for NES, SNES and Game Boy 2P. The
difference: there is no game file. A MiSTer arcade game is an MRA, from which
Main assembles the ROM out of the player's own zip, so nothing is reloaded or
sent. Both sides check instead that they assembled exactly the same ROM.

### 12.1 The core

- The arcade cores update_all installs for Bubble Bobble are Jotego's
  (`jtbubl` from `jotego/jtcores`, MRA `<rbf>jtbubl</rbf>`). Netplay is built
  into those, in their common framework **jtframe**, so the same work serves
  the other jtframe cores later.
- **The netplay core sits next to Jotego's, it never replaces it:** file
  `_Arcade/cores/jtbubl-netplay_<date>.rbf`, loaded by its own MRA, a copy of the
  player's *Bubble Bobble (US, Ver 5.1)* MRA (English; set `bublboblr`, from
  `bublbobl.zip`) with `<rbf>jtbubl-netplay</rbf>` and ` [netplay]` in its name (`tools/deploy.sh <ip> arcade`). Main picks the core for
  `<rbf>jtbubl</rbf>` as the last file named `jtbubl` + `.` or `_`, so the `-`
  keeps the normal MRAs on `jtbubl.rbf`; update_all does not touch the netplay
  files. Both players use the netplay MRA (the ROM check does not depend on the
  MRA's file name). (The `neptuno-fpga` Bubble Bobble repository is
  Jotego's older port for another board, not the MiSTer core.)
- Jotego builds MiSTer cores with Quartus 20.1 (`jotego/jtcore20`); see 12.6.

### 12.2 Main_MiSTer: the game and the session

- `System` gets `SYS_ARCADE = 3`, chosen for a core loaded from an MRA
  (`is_arcade()`) whose configuration string has the option
  `O[127:126],Netplay,netplay.ini,Off,Host,Join` (status bits `[127:126]`,
  the same values as the other cores' *Netplay*). Arcade cores without it are
  not touched.
- `mra_loader.cpp` calls three hooks: `netplay_note_arcade_rom(index, md5)`
  when a `<rom>` node is finished (the md5 Main already computes for
  `asm_md5` over the data it sent), `netplay_note_arcade(xml, nvram)` at the
  end of `arcade_send_rom()`, after the ROMs and the DIP switches have gone to
  the core, and `netplay_note_dip()` in `arcade_sw_send()`.
- **The ROM check.** `rom_md5` in HELLO is the md5 over `{index u8, md5[16]}`
  of each `<rom>` node that sent data, in index order, the last node per index
  (as the core holds it; a later `index="0"` node after a valid one sends
  nothing and does not count) (`rom2_md5` = `rom_md5`). So
  the ROM data, the order Main assembled it in and the core's header bytes (for
  Bubble Bobble the PCB type and `<rom index="1">`) all count, but not the
  MRA's or the zip's file name. A difference gives `REJ_ROM`, shown as
  "Different ROM set (MRA or zip)". `core_build` is the core's `V,` string
  (jtframe: the commit), so a core that update_all has updated on only one side
  gives `REJ_CORE`, "Different core version (update both)".
- **Starting a session.** The MRA load is the game load: `netplay_note_arcade`
  starts a session with the OSD *Netplay* option, or `mode=` in `netplay.ini`
  for *netplay.ini*. As there is no later game load, a change of the OSD
  option while the core runs starts (Host, Join) or stops (Off) a session. A
  change counts once the OSD is closed, or after it stood 1.5 s with the OSD
  open, so stepping through Off, Host and Join does not start sessions.
  A DIP switch the player changes in the OSD starts the session again (12.4).
- `sav_md5` is zeros. A game whose MRA has `<nvram>` is refused
  (`REJ_NVRAM`, "Games with NVRAM are not supported yet"): its NVRAM is the
  player's own and has changed since it was loaded.
- The OSD Reset, the cheats and the pause are the core's matter (12.3).

### 12.3 The core's netplay module (requirements)

The module is the GB2P/NES one (`rtl/netplay.sv`, the same states, CTRL and
rings), added in jtframe so every jtframe core gets it:

- Mailbox at `0x3C000000` as NES and Game Boy 2P, `MAGIC` = `0x3130504E44435241`
  ("ARCDNP01"). The address must not collide with the DDR3 a jtframe core uses
  itself: screen rotation writes at `0x24000000`–`0x2BFFFFFF`, so it does not.
  The mailbox shares the video DDR3 client (`jtframe_np_ddrarb`): rotation keeps
  priority, the mailbox takes the bus between two of its writes. Cores whose
  video client reads DDR3 (the DDR3 line-frame buffer, `JTFRAME_MR_GAME_DDR`)
  are refused at build time.
- Code: `target/mister/hdl/jtframe_netplay.sv` (the protocol),
  `jtframe_np_board.sv` (controls, reset, pause between the board and the game;
  also used by the Verilator test bench), `jtframe_np_ddrarb.sv`; the macro
  `JTFRAME_NETPLAY` (in the core's `macros.def`, `[mister]`) builds it in and
  adds the OSD option.
- **Frame tick:** the start of the emulated vertical blank (jtframe `LVBL`
  falling), from the game's own video timing: frame k starts on the first
  clock in which the game's `LVBL` reads low.
- **Freezing the game.** Everything a jtframe game does advances on clock
  enables: the ones `jtframe mem` generates from `mem.yaml` (`jtframe_gated_cen`,
  CPUs and sound) and the pixel enables (`jtframe_pxlcen`, video). With
  `JTFRAME_NETPLAY` both get a `hold` input that freezes them completely: no
  pulse is lost and none is caught up afterwards, so a held clock does not exist
  for the game. The clock in which a frame starts is always held, plus 4 more,
  so INPUT[k] reaches the game before its next enable; the hold lasts as long
  as INPUT[k] is missing. The held pixel enable stops the scaler's input, so
  HDMI repeats the newest frame; `HDMI_FREEZE` is not used (a freeze where a
  frame ends makes ascal skip a buffer switch and show a frame two frames old
  once: a flicker on every stall, seen on hardware). Only cores
  whose game logic runs entirely on those enables qualify (checked per core;
  `jtbubl` does).
- **No SDRAM in the game's timing.** jtframe holds a CPU's clock enable while
  its ROM read waits for the SDRAM and catches the lost pulses up afterwards,
  while the pixel enables do not wait. The SDRAM's latency (its refresh phase,
  the other buses) differs between two MiSTers, so the order of the CPU, sound
  and pixel enables differed too: measured in the test bench, 58 of 60 frames
  with the same picture, and on hardware DESYNC after 876 and 13863 frames.
  Waiting without catching up would cost the time the CPUs wait (12 % for
  `jtbubl`). So with `JTFRAME_NETPLAY` the CPUs read their ROMs from block RAM
  (`mem.yaml` `mainrom`, `subrom`, `sndrom` with `when: [JTFRAME_NETPLAY]`,
  loaded from the same download; the SDRAM buses stay for the layout and are
  left idle): a read's `ok` drops for exactly the clock after an address change.
  Only the graphics read the SDRAM, which decides no game timing. `jtbubl`:
  465 of 553 RAM blocks. The test bench checks the order of the enables per
  frame (`np_ilv`): identical in all frames.
- **The CRC covers the game state** (`JTFRAME_NP_STATE`): every write of the
  main and sub CPUs, address and data, taken in its first clock, instead of the
  picture. The graphics still read the SDRAM, and a line that is late on one
  MiSTer changes the picture without the games being out of step (a desync
  after 17522 frames with identical cores on hardware). `np_test --corrupt F`
  gives the join other input in frame F: CRC mismatch at frame F.
- The core's version (`V,` in the configuration string, compared by Main) is
  jtcores' commit, so `tools/jt_build.sh` refuses to build uncommitted changes.
- **RAM.** Block RAM keeps what the game left in it across a reset (high
  scores, for instance), so two MiSTers that played before would start a
  session from different RAM (seen on hardware: DESYNC at frames 876 and
  13863). While the game is held in reset (ARMED, PRIME) every game RAM is
  written with zeros through `jtframe_np_ramclr`, in front of each RAM's first
  port (`np_ram` = 1; the address steps on the RAM's clock enable). For
  `jtbubl`: work and comm RAM, the four VRAMs, the two palette RAMs, the sound
  CPU's RAM (`jtframe_sysz80`) and the MCU's internal RAM (`jtframe_6801mcu`,
  whose simulation model cleared it on reset while the FPGA did not: netplay
  sims no longer do). The test bench's `--dirty-ram` fills the join's RAM with
  a pattern before its session (`np_ram` = 2).
- **Session start.** In ARMED and PRIME the game is held in reset while its
  video timing runs on (jtframe's video timers have no reset). Frame 0 starts
  at an `LVBL` fall once INPUT[0] and INPUT[1] are in hand: reset is released
  there and the clock enable generators restart from zero (`clr`), so both
  sides start at the same video position and enable phase. The game's line
  buffers still hold a picture from before the session, so the CRC of frames
  0 and 1 covers only the input; from frame 2 it covers every visible pixel
  (`pxl_cen & LHBL & LVBL`, 8 bits per colour).
- **Input:** 12 bits per player, entries as SNES (`{f[11:0], sess[7:0],
  joy[11:0]}` in both halves): bits 3:0 Right, Left, Down, Up; 9:4 buttons 1–6;
  10 Start; 11 Coin. The host is player 1, the join player 2; each side's own
  player 1 controls are its `LOCAL`. Service and test buttons and the tilt are
  held off.
- **Session start:** in ARMED the module holds the game in reset and clears
  the game's RAM (everything the game writes) to a fixed value, so both sides
  start equal without a ROM reload. Main sends the session's DIP switches
  meanwhile (12.4). PRIME and RUN as in section 3.
- While netplay is active: the OSD Reset, the core's pause (also the one on an
  open OSD), cheats and hiscore loading have no effect on the game.
- DIP switches (download index 254): taken in IDLE and ARMED (Main sends the
  session's in ARMED). One in PRIME or RUN (a player changed a switch in the
  OSD) sets the `RELOAD` error, so the session ends cleanly before Main starts
  it again, instead of running a few frames with other switches than the peer.

### 12.4 Protocol version 4 and the DIP switches

- UDP **version 4** for arcade: as version 3 (system byte = 3, `u16` input
  samples, of which 12 bits are used; `rom2_md5`, `boot_md5` (zeros) and
  `rtc_time` after `sav_md5`), plus `dip u64` right after `rtc_time` (before
  `settings`), in HELLO and HELLO_ACK. `settings` is 0. A peer of another
  console gets `REJ_OTHER_SYSTEM` in its own version.
- **The DIP switches are the host's.** The join takes `dip` from HELLO_ACK. In
  place of the ROM reload (section 4, step 3) Main sends the session's switches
  to the core (`arcade_sw_send`) without saving them: the player's `.dip` file
  is not changed, also not when the OSD's DIP page is opened meanwhile. Main
  remembers which session they were sent for; once that session is over (an
  end, a refusal after arming, OSD Off, a new session) the player's own come
  back. A host offers its own switches, also right after it was a join. A DIP switch changed in the OSD during a session becomes the
  player's own and starts the session again.
- Recordings: `NPR3` with system 3 and `dip u64` after the system byte; a
  replay plays with the recorded switches.

### 12.5 Server and lobby

- The core field in REG is the core's own name, the OSD's title
  (`user_io_get_core_name(1)`, `JTBUBL`), the same for every MRA of the core;
  not Main's core name, which for an MRA is its set name (`bublboblr`) and
  differs per version of a game. The game is the MRA's file name
  without `.mra`, the md5 `rom_md5` (12.2). The server needs no other change:
  rooms match on core and md5. Every core other than `NES`, `SNES` and `GB2P`
  is an arcade core: the status page lists it with its core's name, and an
  *Arcade* tab with the open arcade rooms in place of a library; the main
  menu's room list (below) takes these rooms and keeps those whose game is one
  of the player's MRAs.
- Arcade games never come from the server. The host loads the netplay MRA and
  picks OSD *Netplay → Host*.
- **Rooms in the arcade menu:** with `server=` set, Main mounts a RAM folder
  `_Arcade/_Netplay` once the MRA is loaded and keeps one MRA per waiting room
  of the same core in it, `<name> - <game>.mra`: a copy of the player's own MRA
  with the host's MRA name (searched in `_Arcade` and its folders; none: the
  room is not shown), with `<!-- netplay room: <id> -->` after the root tag.
  Loading one joins that room. An MRA load reloads the core and restarts Main,
  so the folder is not unmounted by `netplay_stop()` and the room is read back
  from the file; the loaded room's file stays until its session is over.
  OSD *Netplay → Join* without a picked room joins the room with the same ROM
  when it is the only one waiting (the `*` room of section 7).
- **Rooms inside the core:** with `JTFRAME_NETPLAY` jtframe's OSD has
  *Join room* (`F9,MRA,Join room`) under the Netplay option. Main's file
  browser opens it in `_Arcade/_Netplay` (that folder is its home), so the
  rooms are picked where NES and SNES pick theirs, in the core's own menu.
  `user_io_file_tx()` hands the pick to netplay (`netplay_take_file()`), which
  joins the room in the file without a core reload; nothing is sent to the
  core (jtframe ignores download index 9 anyway). Without `server=` the entry
  says "rooms need server= in netplay.ini"; with OSD Netplay Off it says so.
- **In the main menu** (no core loaded, `server=` set) Main keeps the same
  folder up to date with the waiting rooms of every arcade core (any core but
  `NES`, `SNES`, `GB2P`), so a
  player sees them before loading any MRA; loading one stops that lobby (core
  change) and the folder stays for the MRA load.

### 12.6 Open

- Building jtframe cores: Quartus 20.1 (Docker image `jotego/jtcore20`),
  `tools/jt_build.sh bubl` -> `jtcores/release/mister/jtbubl.rbf`. Quartus 20.1's own
  `libudev.so.1` crashes `quartus_map`; the script preloads the system's.
- jtframe with netplay lives in `jtcores/` (branch `netplay`, patches in
  `patches/jtcores/`), based on jtcores `15d60ca4f` (2026-10-23), the jtframe of
  the released `jtbubl` core: jtframe's MiSTer video changes of 2026-11-03..07
  draw the OSD across the whole screen width (seen on hardware). T2a: `jtframe/bin/np_sim.sh bublbobl [options]` from
  `cores/bubl/ver/np` (ROM zips in `~/.mame/roms`).

### 12.7 Tests (arcade)

| # | Test | Passes when |
| --- | --- | --- |
| T3 | Engine tests (HELLO v4 with `dip`, 12-bit words, the host's DIP switches, other ROM set, other core version, NVRAM, other console, record/replay with `dip`) and `NP_SYSTEM=arcade` UDP runs (direct, OSD mode, through a server, `direct=no`, room from the main menu, *Join room* in the core with a second host waiting with the same game, a join without a room refused while two rooms wait): no reload, both play with the host's DIP switches, the join's own come back after the session | `PASS` |
| T2a | `jtbubl` with the netplay module in Verilator, two machines, a fake HPS each | the same CRC every frame for ≥ 600 frames |
| T4 | Quartus build of `jtbubl` with netplay | timing met |
| T5a | Replay on one MiSTer, ≥ 36000 frames of Bubble Bobble | "replay OK" |
| T6a | Two MiSTers through the lobby | 30 min of a two-player game without a CRC mismatch |

## 13. GBA Wireless Adapter (v5: T2w, T2w-u, T3w and T4w done; hardware (T5w): a Pokémon FireRed/LeafGreen battle and LinkUniversal_stress (packet loss, packet sync) through the server)

Games that support Nintendo's GBA Wireless Adapter (AGB-015) play over the
internet: Apotris, Pokémon FireRed, LeafGreen and Emerald, Mario Golf Advance
Tour and others. Unlike sections 7 to 12 this is **not lockstep**: each MiSTer
runs one GBA, and the adapter is emulated. The adapter's own protocol already
lets the game wait for the other side (the "ready" handshake after every word
and the Wait command), so internet latency only slows the link down; it does not
desync anything. Link-cable games stay with the lockstep plan (GBA 2P,
`research/gba2p-plan.md`).

Sources: the adapter protocol as documented by afska and davidgfnet
(gba-link-connection, `docs/wireless_adapter.md`), and gpSP's adapter
emulation (`rfu.c`, `serial.c`, GPL-2.0-or-later, David Guillen Fandos), which
Main's adapter is ported from.

### 13.1 The core

- Base: MiSTer-devel `GBA_MiSTer` `master` (`93790a0`); it runs Apotris on the
  MiSTer (tested with its own BIOS and the user's). The core's serial port is a
  stub today (a transfer takes its time and raises its IRQ, no data moves).
- New: the serial port in **Normal mode, 32 bit**, for the adapter only
  (OSD *Link port: Off / Wireless Adapter*). With the adapter selected it
  behaves as gpSP does:
  - **RCNT** GPIO mode: SD going high resets the adapter.
  - **Internal clock** (GBA is master): writing SIOCNT with Start sends
    SIODATA32 to the adapter; the transfer ends (Start cleared, SI = 1, IRQ if
    enabled) when the adapter's answer word is in SIODATA32. While the adapter
    has no answer yet, the transfer simply lasts longer.
  - **SI/SO handshake**: internal clock: SO rising makes SI go low ("adapter
    ready"); external clock: SO rising makes SI go high, SO falling makes it low.
  - **External clock** (after Wait, SendDataWait, RetransmitAndWait the adapter
    is master): when the GBA has Start set with external clock and SI = SO = 0,
    the adapter's next pushed word lands in SIODATA32, Start clears, IRQ.
- `gba_rfu` (new, in the core) handles the word level so the HPS is asked
  **once per command, not per word**:
  - the NINTENDO handshake (13.2 rule) in the FPGA;
  - a command `0x9966LLCC` and its LL words are collected; the complete
    command goes to the mailbox; the answer (ack word with its length, then the
    data, or `0x996601ee` + error) comes back and is streamed word by word;
  - pushed words (the adapter's events in Wait mode: `0x99660028` data,
    `0x99660029` disconnected, `0x99660027` timeout, `0x99660128` with the
    missed clients) come from the HPS as a list and are sent when the GBA is
    ready for them;
  - every other GBA word is answered `0x80000000`.
- Mailbox: in DDR3, at an address the core does not use (GBA uses DDR3 for the
  second ROM copy, savestates and rewind: the address is chosen in 13.3), on its
  own `ddram.sv` channel. Words carry a sequence tag in both halves (SPEC 7
  rule: Cortex-A9 may tear 64-bit stores).

### 13.2 Handshake rule (in the FPGA)

Reset (SD high, or the core's reset) puts the adapter in RESET. In RESET it
answers `0` and moves to HANDSHAKE when the GBA's low 16 bits are `0x494E`. In
HANDSHAKE it answers `(sent << 16) | (~previous_sent & 0xFFFF)` and moves to
COMMANDS when the GBA sends `0xB0BB8001`.

### 13.3 Mailbox

At `0x3C000000` (byte offsets; every header carries its tag in both 32-bit
halves; `rtl/gba_rfu.sv` and `support/netplay/rfu_mailbox.cpp`):

| Offset | Content | Written by |
| --- | --- | --- |
| `0x000` | magic "GBARFU01" | FPGA |
| `0x008` | status `{resets16, 16'h0}` x2 (resets: SD pulses) | FPGA |
| `0x010` | command `{seq16, cmd8, len8}` x2, after its data | FPGA |
| `0x018` | command data[0..31] `{0, word}` (each word as it arrives) | FPGA |
| `0x200` | answer `{seq16, flags8, len8}` x2, after its data (flags bit 0: error, data[0] the code) | HPS |
| `0x208` | answer data[0..63] `{seq16, index16, word}` | HPS |
| `0x500` | event `{eseq16, 8'h0, n8}` x2, after its data | HPS |
| `0x508` | event data[0..3] `{eseq16, index16, word}` | HPS |

The HPS's data words carry their header's sequence number and their index,
and the FPGA reads a word again until its tag is right: the FPGA reads the
header first and may otherwise see a data word that has not landed yet (the
HPS writes through the L3, the FPGA reads through its own SDRAM port). The
event words are read right after their header, so an untagged stale word was
pushed to the GBA (Pokemon then waits 100 ms in its slave handler and resets
the adapter: "communication error").

### 13.4 Main_MiSTer: the adapter

- `support/netplay/rfu.cpp`: gpSP's command processing (Hello, Setup,
  Broadcast, StartHost, EndHost, BroadcastRead start/poll/end, PollConnections,
  Connect, IsConnectionComplete, FinishConnection, SendData, SendDataWait,
  ReceiveData, Wait, DisconnectClient, Bye, SignalLevel, VersionStatus,
  SystemStatus, SlotStatus, ConfigStatus, RetransmitAndWait) on the HPS, in the
  netplay thread; it answers a command within a few hundred microseconds.
- A host's Wait after SendDataWait or RetransmitAndWait ends with "sent"
  (`0x99660028`) as soon as every client has acked the data. Clients that have
  not acked yet are reported (`0x99660128`, bits 0-3 the clients that got it,
  bits 8-11 always clear) only after the Setup's retransmissions **and at least
  250 ms**: a real adapter retransmits within milliseconds, the internet takes
  tens of them, and Pokemon ends the link with "communication error" when it
  sees misses. Setup's retransmission count 0 means never report a miss. A
  silent client is dropped after 4 s.
- Up to 5 adapters per room (1 host, 4 clients), as the hardware.
- Started by the OSD option; `netplay.ini` `server=` and `key=` as for the
  other cores. Without `server=`: `peer=` connects two MiSTers directly.

### 13.5 Network

- v1 is two MiSTers. They pair exactly as the other cores do (OSD Netplay Host
  or Join, `peer=` or the server's rooms, hole punching, relay; SPEC 7). The room
  is the core `GBA` with the game's name, but the match does **not** require
  the same md5: FireRed and LeafGreen talk to each other over the adapter.
- On top of that pair the game's own wireless menus work as on real hardware:
  one GBA hosts (StartHost broadcasts), the other searches (BroadcastRead lists
  the peer's broadcast), connects, sends and receives. gpSP's packets (RFU1:
  broadcast, connect request/accept/reject, disconnect, host data, client data,
  client ack) go to "the other player" instead of RetroArch's netpacket peers.
- They need order and delivery: a reliable channel inside the session
  (sequence number, ack, in order; the oldest unacked packet is resent after
  1.5 round trips + 10 ms, 30 to 100 ms, the others after 100 ms: the receiver
  keeps what came after a gap, and homebrew (gba-link-connection) gives up
  after 10 frames without new data), a new packet type next
  to the lockstep ones. Packet: `NPW1` type seq16 ack16 len16 version (2)
  from32 to32, then the data. `from`/`to` are random session ids, one per
  loaded game: data and acks of another session are ignored, and a HELLO with a
  new id means the other player loaded the game again, so both sides start
  over (sequence 1, nothing old kept). The oldest packet unacked for 3 s, or
  the other side silent for 10 s: resend once a second.
- A game load with the same Netplay mode and room as before keeps the place on
  the server and the way to the other player; only the link starts over (a new
  session id). A host that opened a new room instead would leave a join that
  already got the old one asking for a room that is gone.
- More than two players (the adapter allows five) needs rooms of up to five on
  the server: later (13.7).

### 13.6 Tests (wireless)

| Test | What | Pass |
| --- | --- | --- |
| T2w | `make -C GBA_MiSTer/npsim t2w`: the whole core in Verilator with `gba_rfu`, the mailbox served by Main's own `rfu_mailbox.cpp`/`rfu.cpp`, and a second adapter as the peer; the test ROM `npsim/rfutest.s` resets the adapter (SD), does the handshake and Hello, VersionStatus, Setup, Broadcast, StartHost, SystemStatus, a refused Connect, PollConnections, Wait (event pushed by external clock), ReceiveData, SendData | all 18 results as expected and the peer receives the host's data: `PASS T2w` |
| T2w-u | `make -C GBA_MiSTer/npsim sertb`: `gba_serial` (GHDL) and `gba_rfu` in Verilator with Main's `rfu.cpp`/`rfu_mailbox.cpp`; the CPU is Pokemon FireRed's librfu (pret: `sio32intr_clock_master`/`_slave`, their SI/SO handshakes and timers) joining a host adapter over a 20-60 ms network: search, Connect, Wait, the host's data 50-275 ms later pushed as `0x99660028`, `0x80000000`, ReceiveData; also with the HPS's mailbox writes late (2-50k clocks) and out of order | `PASS sertb` in all five runs |
| T3w | `test_rfu` (two adapters in one process: the whole command flow, events, timeouts, junk and hostile packets under ASan), `test_rfu_link` (2000 packets each way over a network that loses, duplicates and reorders: all arrive once and in order; the other side loading its game again mid-game: both start over and data flows again; a peer that never acks gets resends once a second; a lockstep peer and another version are named), and `NP_SYSTEM=gba` UDP runs (direct, through the server, relay only): two Mains with a faked `gba_rfu` side, different games, find each other's room, connect, exchange data both ways; through the server, the host or the join loads its game again after the first exchange and a second exchange follows over the same room | `PASS` |
| T4w | Quartus build of GBA with the adapter | timing met |
| T5w | Two MiSTers: afska's `LinkWireless` demo and an Apotris 2-player battle over the wireless adapter through the server | the match runs to the end |

### 13.7 Later

Wireless multiboot; playing against RetroArch gpSP (its own netpacket protocol);
more than 2 players tested on hardware.

## 14. Neo Geo (v6, released in v0.6: verified in simulation (T2n, T3n) and on hardware, two MiSTers through the lobby server)

The MiSTer Neo Geo core (`NeoGeo_MiSTer`, MiSTer-devel) with lockstep netplay,
as sections 7 to 12: only the controllers cross the network, and both MiSTers
run the same frames. First version: cartridge systems in Console (AES) mode, two
players, joysticks, memory card unplugged. Not with netplay: Neo Geo CD,
multitap, spinner and mouse.

### 14.1 Determinism (normative)

**Requirement:** started as in 14.2, two MiSTers make the same writes with both
CPUs (68000 and Z80: address, data and order per CPU) in every frame, from the
first frame in which the 68000 runs, whatever the DDR3's timing, the phase the
PLL locked in, and the time between the core's load and the reset's end.

The upstream core does not meet it. What the netplay core changes:

- **The Z80's ROM (M1) is in the SDRAM**, not in DDR3. DDR3 is shared with the
  HPS and the scaler and answers when they let it; the Z80 waited 3 to 6 % of
  every frame for it, a different time on every MiSTer, and an interrupt then
  met another instruction. The core copies M1 from where Main_MiSTer puts it
  (DDR3 `$32000000`, load index 9) to SDRAM `$0100000` (the megabyte only the
  CD systems use) with its memory copy, so Main's loader is unchanged, and
  `sdram_mux` serves the Z80 after the 68000 and the graphics. The SDRAM is the
  core's own and synchronous to it: a read takes a number of clocks that
  follows from the core's state. The Z80 waits (`nWAIT`) until its byte is
  there, normally not at all (a read is done in 8 to 9 clocks of 96 MHz, the
  Z80 has 24).
- **The YM2610 never stands still for DDR3** while Netplay is Host or Join
  (`np_on`). Upstream stops its clock enable when an ADPCM byte is late; its
  timers interrupt the Z80. A late byte is then the byte before it (sound only:
  what the CPUs read of the ADPCM channels counts addresses, not data).
- **Timing constraints that hold on the hardware.** A path that the timing
  constraints allow two clocks may arrive in the first or the second, on one
  MiSTer or run otherwise than on another; simulation always takes the first.
  Upstream gave every path from the Z80 two clocks (`NeoGeo.sdc`); its bus is
  looked at on every clock (the SDRAM's M1 reads at 96 MHz, the port and NMI
  edge detectors), so only the Z80's own paths keep two clocks. Seen on
  hardware with the per-frame diagnostics (14.3): a replay on the same MiSTer
  parted from its recording at frame 10, the Z80 having waited for the SDRAM
  188 times less in frame 9, the simulation equal to the replay.
- **Counters start from the end of the reset.** The reset ends on a fixed
  raster position of the free-running picture, so what is tied to the picture
  is the same on both MiSTers; what is not must not run through the reset:
  the YM2610's clock dividers stand at zero during it and its slot counter
  starts at slot 0 when it ends (`jt12_div`, `jt12_reg`); the LSPC's timer and
  the auto-animation counters take the reset pulse `nRESETP` on any clock (it is
  one 24 MHz cycle long and missed their enables); the SDRAM's refresh counter
  of the reset phase starts again once a frame (`sdram_mux`). The LSPC's divide-by-3
  (8 MHz) and the Z80's 4 MHz (`lspc2_clk.v`) start with the reset as the
  picture does: free-running, their phase to the picture was whatever the
  FPGA's start and the time before the session left, and two MiSTers ran the
  Z80 up to 4 clocks of 24 MHz apart (seen on hardware with the trace: host
  and join apart from the Z80's first event, the join equal to the bench; the
  bench with the divider started in another state gives the host's numbers).

### 14.2 Session start

- A session starts on **a core that has not run since it was loaded** (FPGA
  configuration): the reset clears neither the RAMs nor the CPUs' registers nor
  most of the LSPC's, and a game that ran before leaves them behind (in
  simulation: 361 signals in 56 modules differ after 30 frames and a reset,
  and the 68000's first frame with them).
- So Main_MiSTer arms netplay (CTRL enable, 14.3) **before** it loads the ROM
  set, and the core's module keeps the machine in reset from then on (ARMED,
  PRIME). The reset is released at the first start of a vertical blank with
  INPUT[0] and INPUT[1] in hand and no load going on; frame 0 starts there.
  The picture runs through the reset and the machine leaves it a fixed number
  of its frames after the release (the reset counter, then the watchdog's 8
  frames): released anywhere else in the picture, one MiSTer's machine would
  start a frame earlier in the session than the other's (T2n: frame 0 of
  different lengths, the 68000's first writes in frame 7 or 8). When the machine has left reset since the FPGA
  was loaded (STATUS bit `ran`; Main_MiSTer keeps the same fact itself: a ROM set
  was loaded since the core was), Main_MiSTer loads the core (RBF) and the ROM
  set again before a session (14.4).
- The machine starts the same way however long it waited: everything is reset
  until the release (14.1, `--start-delay` in T2n).
- **Not on a boot ROM.** When the core starts, Main_MiSTer sends
  `bootrom/neogeo.rom` if the SD card has one (any core: `bootrom/<name>.rom`,
  ioctl index 0). The core normally leaves reset on the first load of any kind,
  so the machine ran that BIOS, with whatever game the SDRAM still held from
  before, until the player picked a game, and the 68000's registers kept that
  run into the session (seen on hardware: `movem` in frame 10 stored A1/A2 =
  `$C1471C`, left by the BIOS's cartridge check; 15.5 s run before the session;
  a fixed CRC per MiSTer, DESYNC at frame 10). With the OSD's Netplay option on
  (`[46:45]` not Off = 1; netplay.ini is 0) and a cartridge system, the machine therefore stays in
  reset until a game's program arrives (P1/P2, straight or as the loader's copy
  command); with Netplay Off the core behaves as before. T2n `--bootrom F`.
  The trace's first event (14.3) tells how long the machine ran before a
  session.
- **Not before the save file is in.** At the end of a load the core reads the
  game's save file (backup RAM and memory card, 72 KB) through Main_MiSTer, one
  sector at a time as Main's main loop gets to it, and holds the machine in
  reset while it does (`bk_loading`). The module counts that as a load: the
  release waits for its end. Otherwise one MiSTer's machine leaves reset later
  (the reset restarts the 8-frame watchdog reset), and the session parts where
  the machines start (seen on hardware: DESYNC at frame 8 and 11, also when
  one MiSTer replayed its own recording; T2n `--sd`). The memory card stays
  unplugged during a session, so what the file holds is never read.
- OSD: `oDE,Netplay,netplay.ini,Off,Host,Join` (status `[46:45]`), read by
  Main_MiSTer only.
- While a session is active: the session's input for both players (the host
  is player 1), memory card unplugged, no multitap, spinner or mouse, the OSD's
  Reset and the user button do nothing, the YM2610 never waits for DDR3.

### 14.3 The core's netplay module (`rtl/netplay/neogeo_netplay.sv`)

- While ARMED the module takes the session's id from every CTRL it reads: Main
  arms with session 0 before the ROM set loads, before the players agree on one.

The arcade module (12.3) without jtframe, with these differences:

- **Mailbox** at `0x3FC00000` (the Neo Geo loader stages sprites up to
  `0x3E000000`), the NES/arcade layout, `MAGIC` = `0x3130504E47454F4E`
  ("NEOGNP01"), on its own 64-bit channel of the core's `ddram.sv` (after the
  ADPCM reads, before the load-time copy). STATUS `{frame, 4'b0, ran, state,
  error, stalls}`. Input entries as arcade: 12 bits per player, `3:0` Right
  Left Down Up, `7:4` A B C D, `8` Start, `9` Select, `10` Coin, `11` the core's
  bit 11; the core's combination buttons (A+B, C+D) are folded into A–D on the
  sending side.
- **Diagnostics** (not the protocol): `DBG` at `+0x2800`, frames 0–127 of a
  session, two words each: `{Z80 write CRC, machine clocks}` and `{Z80 SDRAM
  wait samples, machine clocks the 68000 waits for the SDRAM, Z80 writes,
  68000 writes}` (Main's file still calls the second column `late`). Main_MiSTer
  clears it when a session starts and writes it with the CRCs to
  `netplay/neogeo-dbg-<mode>.txt` after frame 130 or when the session ends;
  `neogeo_sim --session` prints the same (`D` lines), so a MiSTer's run can be
  set against the bench's and two MiSTers' runs against each other. `TRACE` at
  `+0x3000`: the first 512 events of a session, 64 bits each as the core
  makes them, kind in bits 31:28, in the same file (`T` lines: bits 63:32,
  kind, 23:16, 15:0) and from the bench. `NP_TRACE68` in `neogeo.sv` picks
  the source. The Z80: `{machine clocks since the release, kind, data,
  address}` (kinds: 1 Z80 port write, 2 port read with the value read, 3
  interrupt acknowledge, 4 NMI, 5 YM2610 IRQ line, 6 the 68000's sound
  command). The 68000 (the default since the Z80 matched): 7 a write whose
  data or strobes differ from the last one traced in its part of the map
  (eight parts), with the machine clock in the frame in units of 8, its
  address (bit 16 left out) and data; 8 the start of each frame; 9 an
  interrupt acknowledge; 10 a read outside the BIOS ROM and the LSPC, as 7;
  11, the first event, made at the release: the machine clocks it ran before
  the session (since the FPGA was loaded), times armed, times dropped to IDLE
  (all, and for a dead heartbeat). `npsim/trace68.py` decodes one file or
  compares two.
  Seen with it on hardware: a recording equal to the bench event for event
  and clock for clock; one replay of it with a single bit different in a
  value the Z80 had read from memory (01/09, event 173), another replay equal
  throughout (8279 frames).
- **Heartbeat:** CTRL `{"CTRL", heartbeat[15:0], session, 4'b0, join, run,
  enable}`. Main_MiSTer changes the heartbeat all the time (at least every
  0.1 s). IDLE arms only when the heartbeat moved between two reads, so a CTRL
  word left in DDR3 by an earlier session never arms netplay (DDR3 is not
  cleared when cores change); a heartbeat that stands still for 2^24 clocks
  (0.35 s) ends the session (RUN: error CTRL_DROP).
- **Frame tick:** the start of the machine's vertical blank (`BNKB` falling).
- **Freezing (`hold`):** every clock enable of the machine comes from the core's
  24 MHz pair (`CLK_EN_24M_N/P`); `hold` stops it, so no pulse is lost or caught
  up. `hold` is a register: the freeze starts in the clock after the tick, the
  same clock of the machine on both MiSTers. Every frame start is held at least
  `HOLD_MIN` = 64 clocks, longer while INPUT[k] is missing: an SDRAM read in
  flight at the tick ends inside the hold on every MiSTer, so a hold's length
  never reaches the machine. Unlike SNES (10.1) clock enables are enough here:
  the requirement is shown in simulation (T2n: different hold lengths give
  identical writes and timing in the machine's own clocks).
- **SDRAM refresh in a hold:** the machine's refresh comes with its picture and
  stops in a hold. A hold older than `HOLD_MIN` asks `sdram_mux` for a refresh
  (`NP_RFSH`, a toggle) every 340 clocks (7.1 µs; the SDRAM needs one per
  7.8 µs) and lasts until 16 clocks after the last one, so the machine never
  meets one. The module decides both, so a hold cannot end while a refresh it
  asked for runs. (Refresh is not modelled in the simulation: the chip model
  keeps its data.)
- **CRC:** over the game state, not the picture: each frame's INPUT, then every
  write of the 68000 in its first clock (address bits 23:1, UDS, data), CRC-32.
  The sprites and the fix layer wait for the SDRAM; the picture is no evidence
  of a desync.
- Picture: the held pixel enable stops the scaler's input, so HDMI repeats the
  newest frame; `HDMI_FREEZE` is not used (arcade, 12.3).

### 14.4 Main_MiSTer (`support/netplay/netplay.cpp`, `SYS_NEOGEO`)

- **The core:** name `NEOGEO` and the OSD option `...,Netplay,netplay.ini,...`
  in its configuration string (the MiSTer-devel core has none: not armed).
  OSD bits `[46:45]`. The room's core is `NEOGEO`; the server hands out no
  Neo Geo games (ROM sets are folders and zips), and there is no room folder:
  Join takes the oldest waiting room with this ROM set (`*`).
- **Protocol:** version 4 (the arcade encoding) with system byte 5. HELLO
  carries `rom_md5` = the ROM set, `boot_md5` = the BIOS files, `settings` =
  `{DIP [9:7], BIOS [22], Video Mode [3], System Type [1]}`, `sav_md5` zeros
  (the card is unplugged). Different: `REJ_ROM` "Different ROM set", `REJ_BIOS`
  "Different BIOS files", `REJ_SETTINGS`; a CD is `REJ_SYSTEM`.
- **ROM set md5:** the program (P ROMs) and M1 as the loader sends them to the
  core (`netplay_neogeo_data()` from `load_rom_to_mem`), in the order of their
  place in the core (P1 `$200000`, P1 second half `$280000`, P2 `$300000`, then
  M1), and the cart's configuration word (protection chips, wait states). So
  the same game matches from a Darksoft folder, a MAME zip or a `.neo` file
  (seen on hardware: two packs of the same game did not match by file). The
  sprites and the ADPCM samples decide no game timing and are left out.
- **BIOS md5:** the system ROM the loader sends (`uni-bios.rom` unless the OSD
  says Original or it is missing, else `neo-epo.sp1` for AES and `sp-s2.sp1`
  for MVS), `sfix.sfix` and `000-lo.lo`, from the folder that holds
  `000-lo.lo` (the ROM set's, or up to two above it).
- **Loading (two calls in `neogeo_romset_tx`):** before the load, with Netplay
  on (OSD Host or Join, or `netplay.ini`), `netplay_neogeo_before()`:
  - the first ROM set since the core was loaded: the thread writes CTRL
    (enable, session 0) with a heartbeat on every loop until the core says
    ARMED (at most 1 s, else "the core did not respond" and no session); the
    load then goes into a machine held in reset;
  - a later one: the machine has run, so Main writes the ROM set's path into
    DDR3 behind the mailbox's rings (`0x3000`: "NNPPEND1", the time, the path)
    and loads the core (RBF) again, which restarts Main; `netplay_start()` takes
    the path if it is less than 30 s old and `netplay_poll()` loads it.
  After the load `netplay_neogeo_loaded()` starts the session as a game load
  does on the other cores.
- **Session:** the engine's as arcade, except: in WAIT_CORE the core must be
  ARMED (not IDLE: "load the game again"); CTRL carries a new heartbeat on every
  step while enabled (`ctrl_word(..., heartbeat)`); the "reload" is nothing (the
  machine waits in reset since before the load). A pre-arm without a session
  ends after 120 s (a load that never finished).

### 14.5 Tests (Neo Geo)

| Test | What | Pass |
| --- | --- | --- |
| T2n | `make -C NeoGeo_MiSTer/npsim det ROM=<romset folder> BIOS=<bios folder>`: the whole core (`emu`) in Verilator, the SDRAM controller its own with an exact chip model; the bench is Main_MiSTer (the loader, and the netplay thread: arms before the load, starts the session, writes INPUT[k] from a fixed script, with a heartbeat) and the DDR3 with adjustable timing. Six sessions: DDR3 with jitter and pauses, DDR3 slower, the other clock phase, the session started 2 and 20 frames later, and input late on 2 to 50 % of the frames by up to 6 frames (holds of different lengths, long ones with SDRAM refreshes); DDR3 and the SDRAM start with different garbage (`--fill`), Main gives different times (`--rtc`), and the save file is read after the load with Main answering each sector after 0 to 60,000 clocks (`--sd`, still going on when the session starts in some runs), and two runs get a boot ROM at the core's start 12 and 25 frames before the ROM set (`--bootrom`; the bench heartbeats only once it has armed, as Main) | per frame of the session both CPUs' writes, their timing in the machine's own clocks (held clocks do not count) and the CRC in the mailbox equal to the reference run's (upstream: the Z80's writes differ from its first frame) |
| T3n | `make -C Main_MiSTer/support/netplay/test`: `test_netplay` (heartbeat word, settings, `ran`, a session on a core not armed is refused, a pre-armed one runs and the core takes the session's id, a heartbeat that stops ends it, a left-over CTRL word never arms); `NP_SYSTEM=neogeo` UDP runs with a fake core that keeps the module's rules: direct, through the server, the host played the game first (core reload: Main's restart with the path in DDR3), the join has the program in two files (same game, other pack), a different ROM set and a different BIOS refused | `PASS` |
| T2n-s | `obj_trace/neogeo_sim --snap` and `snapdiff.py`: every signal of the core 64 clocks after the reset's end, in runs as above | no signal differs (not counted: the SDRAM controller's start-up counter and the framework's OSD button timer) |

## 15. ao486 network card (v0.7: the card (T2e, T4e), Main's wire to the home network (T3e), the rooms (15.4, 15.6: T3e-l, T3e-u), the DOS kit with our IPX and the all-disks install (15.5: T3e-m, T3e-i); on hardware (T5e, T5e-r): DHCP and ping from DOS, Doom and the menu between two MiSTers through the server)

The MiSTer ao486 core with an NE2000 network card, so that DOS and Windows 95
programs can talk to other machines. Not lockstep: each MiSTer runs its own PC,
and only Ethernet frames cross the network, as the GBA adapter's packets do
(section 13). First the card and its wire to the MiSTer's own network; then a
virtual LAN per room through the lobby server (IPX games such as Doom, Duke
Nukem 3D, Warcraft II, more than two players), then Windows 95 with its own
NE2000 driver.

### 15.1 The core (`ao486_MiSTer`, branch `netplay`)

- **The card** is upstream ao486 PR #238 (georgemog, not merged), put on
  master `628ddbc`: an NE2000/RTL8019AS (`rtl/soc/ne2000/`, the device model of
  Minimig-AGA's Ethernet_shmem2 branch) at an ISA I/O base with a selectable
  IRQ, wired into `rtl/system.v`. Frames go through a 64 KB window in DDR3 at
  ARM physical `0x1FF00000` (Avalon word base `0x03FE0000`, the window the
  A2065 and NeXT cores use), on the core's own DDR3 port, shared with the CPU's
  memory by a fixed-priority arbiter (memory first). `sys/` is not touched.
- **OSD** (`P2`): `O[66]` Network Off/On, `O[68:67]` IRQ 11/10/5/3,
  `O[65:64]` the mode, Shared (eth0) / eth1 / MACVLAN / Bridge (tap0), read by
  Main only. The PR put Network and IRQ on `oS`/`oTU` (status 60–62); 60 is
  Low-Res (`P1oS`, since 2020), so Network On changed the video mode. They are
  at 66–68, and the core's `status` wire is 128 bits (it connected 64).
  `O[70:69]` Netplay netplay.ini / Off / Host / Join (15.4), read by Main only.
- **The window's contract** (the core's `ETH_SHM_*`, the PR's
  `sw/nettest/ne2000d.py`): 16-bit values little-endian, a 32-bit value
  `{word+2, word}`.

| Offset | What | Written by |
| --- | --- | --- |
| `0x1000` | FLAGS; low byte bit 2 RX_AVAIL (a hint) | Main sets |
| `0x104C` | the card's MAC, 6 bytes | Main, before the core leaves reset |
| `0x1052` | STATUS, bit 12 COMM_OK (signature and a moving heartbeat seen) | core |
| `0x1088` | heartbeat, 32 bits, changed every pass | Main |
| `0x108C` | signature `0xCAFEBABE`, written last; 0 when Main lets go | Main |
| `0x2C08` | TX request sequence S (1..65535, then 1: 0 is never used), written after frame S is staged | core |
| `0x2C0A` | TX done: the last sequence Main has sent | Main |
| `0x2C40` | TX lengths, 8 × u16, by slot | core |
| `0x3000` | TX slots, 8 × 1536 bytes; frame S in slot S % 8 | core |
| `0x2C04`, `0x2C06` | RX ring head (core), tail (Main), 16 slots | |
| `0x2C20` | RX lengths, 16 × u16 | Main |
| `0x9000` | RX slots, 16 × 1536 bytes | Main |

- The single TX buffer at `0x2000` with its length at `0x2C02`, which the PR's
  `ne2000d.py` reads, is the core's old contract and stays empty (seen on
  hardware: the sequence advanced, the length stayed 0, no frame left).
  The core does not wait for Main: the guest's transmit completes once the
  frame is staged.
- The core fetches the MAC from the window after a reset (the system's or the
  card's own, `base+0x18`) and adopts it only if it is unicast and locally
  administered. It keeps the last adopted one (`station_mac`) through both
  resets: the card's reset puts it, not the built-in `52:54:05:04:03:02`, into
  PAR and the PROM. A DOS driver reads the PROM right after resetting the card,
  before the fetch is done; with the built-in address there, both MiSTers of a
  room would use it (seen on hardware). Only power-up gives the built-in one.

### 15.2 Main_MiSTer (`support/netplay/ne2000.cpp`)

- Called from `netplay_start/stop/poll` (no new hooks in `user_io.cpp`); only
  for ao486 (`is_x86()`), not the PC XT or 286 cores.
- **Start** (the core was loaded, before `x86_init` releases its reset): clear
  the window, the MAC `52:54:05:xx:yy:zz` (the last three bytes of eth0's
  address, which exists also on WiFi, so two MiSTers on one LAN or in one room
  differ), heartbeat 0, then the signature. **Stop** (another core): the link closed, the signature 0.
- **Every pass:** the heartbeat; the mode from the OSD (Network Off, or a mode
  the MiSTer lacks: no link); every sequence after the last sent up to the
  request is sent from its slot, in order, then TX done is written (no link,
  or a length under 14 or over 1536: that frame goes nowhere, as on a card with
  no cable); more than 8 behind, only the 8 newest are still there; received frames go into the ring while it has room (length
  before tail), the rest are dropped (the socket is drained every pass: a
  card that falls behind loses frames, it does not get old ones later); the
  card's own frames echoed by the socket and frames under 14 bytes are dropped.
- **The card's address** is the source address of the guest's frames: the
  eth0 filter and the echo check follow it. The core fetches Main's address
  from DDR3 in the background after the card's reset, and a DOS driver reads
  the PROM right after resetting the card, so it may get the built-in
  `52:54:05:04:03:02` and program the card with that (seen on hardware: DHCP
  went out from it and the replies were filtered away). Group addresses are
  never taken. Since the core keeps the adopted address through its reset
  (15.1), the driver normally gets Main's.
- The host side (AF_PACKET, the MAC filter for eth0, macvlan, tap) is the
  A2065 module's (`support/minimig/minimig_a2065_ethernet.cpp`).

### 15.3 Tests (ao486 network card)

| Test | What | Pass |
| --- | --- | --- |
| T2e | `sim/iverilog/ne2000/run_regression.sh` in `ao486_MiSTer` (Icarus Verilog 12): the PR's 36 benches (the device model through its host port and the ISA bus, TX/RX rings, the mailbox and the arbiter, the station MAC) and `tb_ne2000_mac_reset` (the adopted MAC through the card's reset with DDR3 busy, a new MAC after the system reset, a zeroed window keeps the last) | 36 pass, 1 expected failure (`ethernet_tb`, BF-1 in the imported model) |
| T3e | `make -C Main_MiSTer/support/netplay/test`: `test_ne2000`, the window in memory with a fake core and a fake Ethernet: published over garbage, the MAC's form, the heartbeat moves, Network Off opens nothing, TX from the slot ring: one, several between two passes in order, a bad length skipped, lapped (only the 8 newest), the sequence passing 0xFFFF → 1, without a link nothing sent, RX order and lengths, own echo and runts dropped, a full ring drops, wraps after the core consumes, a missing mode closes, MACVLAN, Off closes, stop withdraws the signature; the room: the MiSTer's link closed, TX to the queue and not the wire, RX from the queue into the ring and the rest waiting, a bounded queue, out of the room the link back | `PASS` |
| T3e-l | `test_eth_link`: two links over a clean and a bad network (20 % loss, 10 % duplicates, reordering): connected, frames whole both ways (also 1514 bytes), runts and oversize not sent, lost after 10 s and back; a restart (new id) followed, a frame of the old pairing refused, lost when the other side goes quiet after starting over, an oversize datagram refused; a lockstep player, another version, junk refused | `PASS` |
| T3e-u | `NP_SYSTEM=ao486` runs of `run_udp_test.sh` (two `netplay.cpp` over UDP, the card as two queues): direct (netplay.ini and OSD) and through a real server with `NP_AUTOJOIN` (hole punching, and `direct=no`); each side's card sends 199 frames; `NP_AO486_REPAIR=host|join`: that side turns Netplay off and on (direct, and through the server for both sides), then both send again; `NP_AO486_NET_OFF=1`: both start with Network Off and only choose Host/Join | all 199 frames arrive whole on each side, none of its own; linked with the other's name; the direct path, or through the server with `direct=no`; after the toggle linked again within 45 s and at least 40 new frames each way; with Network Off at the start both turn it on and link | 
| T5e | hardware, one MiSTer with Ethernet, Network On, Shared, IRQ 11: in DOS `NE2KTEST` from the PR's `sw/nettest`, Crynwr `NE2000 0x60 11 0x300`, mTCP `DHCP` and `PING` | NE2KTEST passes; DHCP gets an address from the home router; ping answers from the router and from the internet |
| T5e-r | hardware, two MiSTers in a room through the server (15.4), Doom 1.9 IPXSETUP with NE2000.COM and NPIPX (15.5) | both find each other and play (2026-11-17; with PDIPX instead neither ever finds the other) |
| T3e-m | `tools/ao486/dos/netplay/qemu_test.sh <DOS disk> <work dir>`: the DOS kit in QEMU (15.5) | `ALL PASS` |
| T3e-o | `python3 -I tools/mister-scripts/test_netplay_onoff.py`: netplay_on, netplay_off and normal_main.py on a fake `/media/fat` with a local database: a netplay `MiSTer_offline` (or none) gets the official binary (zipped or plain database, its own `url` or `base_files_url`, the URL from `downloader.ini`), an MD5 mismatch installs nothing, offline takes `.MiSTer.old` or changes nothing; a normal `MiSTer_offline` is kept and nothing is fetched; netplay_off swaps back after the fix and changes nothing when it fails; netplay_on fixes on an update and when already active, and still switches offline; an update from v0.7: a core only in `_Netplay` moves to `_Netplay/_Cores`, older versions and `_Console` copies go, a test core and the normal core stay, our DOS shortcut points at `_Cores` and the user's does not change, and a second run changes nothing. The scripts before this fail 5 of the 22 | `ALL PASS` |
| T3e-i | `tools/mister-scripts/test_ao486_install.sh <NETPLAY.IMG> <DOS disk> <work dir>`: the all-disks scripts on images in a privileged container (loop mounts): dry run changes nothing; install (the kit from the floppy, NP.BAT, the hook before the game start, `:NPEND` last, CRLF, the backup, a disk without AUTOEXEC.BAT, fsck clean); Windows 95, no-DOS and CD images untouched; again = updated; uninstall byte for byte, a later line stays; refused while ao486 runs; shortcuts: only the MGLs of disks with the menu, to `_Netplay/_DOS Games` with `_Netplay/_Cores/ao486_netplay` (a v0.7 copy with `_Netplay/ao486_netplay` too), a user's file there and the originals untouched, the uninstall removes only ours. The installed copy boots in QEMU to the question and `1` gives the menu | `ALL PASS` |
| T4e | `CORE=ao486 tools/quartus_build.sh`, compared with upstream master built the same way (upstream does not meet its own constraints: `TIMING FAILED` is expected) | worst setup slack and TNS on the CPU clock no worse than about upstream's (2026-11-16: upstream −6.218 ns / TNS −20 260, ALMs 82 %, RAM blocks 79 %; netplay −5.748 ns / −21 378, 90 %, 82 %; with 0003 on 2026-11-17: −6.143 ns, 89 %, 82 %, and the HDMI clock −0.192 ns, positive in the other builds); the core boots on hardware |

### 15.4 The room (Netplay Host/Join)

- **Two MiSTers** with `peer=` pair directly as the other cores do (section 7).
  **Through the server** (`server=`) the room is a LAN of up to eight with the
  server as its switch (15.6). OSD Netplay Host or Join (or `mode=` in
  netplay.ini with the option on netplay.ini). The server's room is core
  `AO486`, game `LAN`; Join takes the open AO486 room with a place. No room
  folder and no way to pick a room: with two or more AO486 rooms open on one
  server, Join gets "N rooms with this game: pick one" and waits.
- **When:** Main's main thread watches the OSD: Netplay Host or Join and
  Network On put the card in the room (`ne2000_room(true)`: the MiSTer's own
  link is closed), anything else takes it out. A change of Netplay counts once
  the OSD is closed, or after it has stood 1.5 s with the OSD open (as arcade:
  stepping from Off to Join passes Host); a change of Network counts at once.
  Either reaches the netplay thread (`lan_thread`) as a new pairing (with the
  server the host opens a new room).
- **One setting:** when a Host or Join choice counts (also `mode=` from
  netplay.ini, at the core load) and Network is Off, Main turns Network On
  (`user_io_status_set("[66]", 1)`) and says "Netplay: network card on. Reset
  the PC (OSD Reset) so DOS finds it." Only at that moment: Network turned Off
  by hand afterwards stays off, and the room with it. The thread
  starts from Off at every core load. There is no game load and no core reload.
- **Pairing again:** ten seconds without a packet from the other side
  ("connection lost"), both sides pair from the start: a new socket, the join
  asks for the open room again. So two MiSTers find each other again after
  either turned its option off and on, or loaded the core again. Through the
  server the host keeps its room id while the core runs (15.6).
- **Frames:** the card's frames cross in two queues of 64 between the main
  thread (which alone touches the window) and the netplay thread (the oldest
  goes when one is full); from the room into the card while its RX ring has
  room, the rest wait in the queue.
- **The link** (`eth_link.cpp`), not reliable and not ordered, as Ethernet is
  not (IPX games and TCP resend by themselves): packet `NPE1` type version (1)
  from32 to32 (big-endian), then the frame (14 to 1536 bytes; a longer datagram
  is refused, not cut); type 0 HELLO, 1 FRAME. `from` and `to` are random ids,
  one per pairing. HELLO every 500 ms until the other
  side has answered with our id, then every second; a side that becomes
  connected answers at once. A HELLO with a new id from the other side (its core
  loaded again) starts over. Frames are taken only from the paired side and
  for this pairing, and sent only while connected (before that they are
  dropped, as on a card with no cable). Ten seconds without a packet: lost.
  Another magic before connecting (a lockstep player, the GBA adapter):
  "the other player is not using the network card"; another version: "different
  netplay version". A frame with its header is at most 1550 bytes of UDP: over
  the internet that is fragmented; the server reads 2048.
- **OSD:** "waiting for player 2 (network card)" / "connecting (network card)",
  "network linked with X (direct|through the server)" (again after the other
  side started over), "the other player started over", "connection lost";
  `netplay.log` every 10 s: frames sent, received, dropped, foreign, the path.

### 15.5 The DOS side: drivers, IPX and the game menu (`tools/ao486/dos/netplay`)

Everything the PC needs, on one install floppy (`NETPLAY.IMG`, built by
`build.sh` with Open Watcom 2.0 in Docker; the compiler is a pinned monthly
build checked by SHA-256). Nothing on the MiSTer side changes.

- **IPX: `NPIPX.COM`** (ours, GPL 2+). Intel PDIPX with the Crynwr NE2000
  packet driver passes no received IPX packet on to the programs (seen on
  hardware with two MiSTers and in QEMU with two NE2000 cards: the packet
  driver hands the frames to PDIPX's handle, a listening ECB never fills), so
  Doom's IPXSETUP never finds the other player. NPIPX is a TSR on the packet
  driver with the Novell IPX interface games use: the far entry from INT 2Fh
  AX=7A00h and INT 7Ah; open/close socket (dynamic sockets 4000h-7FFFh,
  short-lived ones closed when their program ends: INT 21h 00h/4Ch hook, owner
  = the current PSP from DOS's swappable data area), get local target, send,
  listen, schedule IPX/special event (AES, on INT 1Ch), cancel, interval
  marker, internetwork address (network 0, node = the card's MAC), relinquish,
  packet size (1500); SPX answers "not installed". AL = 0 after every call that
  succeeds (Doom checks AL after a send). Frames go out as Ethernet II 8137;
  Ethernet II 8137, raw 802.3 (FFFF) and 802.2 (E0E0) are taken in. A packet
  goes to the first listening ECB of its socket (FIFO); immediate address =
  the sender's MAC; ESR with AL = FFh (IPX) or 00h (AES), interrupts off.
  A send to our own node is delivered locally; broadcasts are not looped back.
- **`NPMENU.EXE /CHECK`** finds the card at 0x300 (a reset sets ISR.RST and
  CR reads back 21h; only when no packet driver owns it) and its IRQ (a
  zero-length remote DMA sets ISR.RDC; with IMR = RDC the line shows in the
  PIC's request register while masked; OSD choices 11, 10, 5, 3). It writes
  `NPLOAD.BAT` (the loads this boot still needs: `NE2000.COM 0x60 <irq> 0x300`,
  `NPIPX.COM`, or nothing when they are loaded) and `NPIRQ.TXT`; exit code 1 =
  a card. No environment variables anywhere: the ready-made ao486 disks have
  no room left in the environment and `SET` fails quietly.
- **The boot choice, `NPMENU /BOOT`** (from AUTOEXEC.BAT through `NETBOOT.BAT
  BOOT`): with no card it says so and returns 0 at once, so the disk boots as
  before with no wait. With the card it does the check (writes `NPLOAD.BAT`,
  loads nothing) and asks "Online" or "Single player"; Single player is
  highlighted and starts by itself after 10 s without a key (the BIOS tick
  counter; keys pressed during the boot are dropped first), so a disk never
  stops here. Any key stops the countdown; Up/Down and Enter, `1`/`O`
  online, `2`/`S`/Esc single player. Exit code 1 = online (load, then the
  menu), 0 = single player: nothing is loaded and the boot goes on to the
  disk's own game.
- **`NETBOOT.BAT`**: with `BOOT` the boot choice, else the check; then the
  loads and the menu in a loop (exit code 2 = run `RUN.BAT` and come back, 3 =
  stop at the DOS prompt, 0 = go on). `NP` (no `BOOT`) brings the menu at once.
  F10 leaves `NPSKIP.FLG`, which the AUTOEXEC hook reads.
- **Install** (`A:\INSTALL` = `NPMENU /INSTALL`): the kit to `C:\NETPLAY`,
  `C:\NP.BAT`, and in `C:\AUTOEXEC.BAT` (backup `AUTOEXEC.NPB`, made once) the
  lines `CALL C:\NETPLAY\NETBOOT.BAT BOOT` and `IF EXIST C:\NETPLAY\NPSKIP.FLG
  GOTO NPEND` before the first `CD ` or `RUNGAME` line (how the ready-made disks
  start their game; else at the end), and `:NPEND` last. Installing again only
  updates the files.
- **All disks at once** (MiSTer Scripts menu, `tools/mister-scripts/
  ao486_netplay_install.sh`, Python 3 in it, as root): for every `.vhd` in
  each `games/AO486` (usb0-5 and fat, any case), the first FAT partition (or a
  FAT image without a partition table) is loop-mounted (vfat) and gets what
  `A:\INSTALL` gives: the kit's files from `games/AO486/NETPLAY.IMG` (mounted
  read-only), `C:\NP.BAT`, and the hook by the same rule (backup once; a disk
  with the hook gets the files only; no AUTOEXEC.BAT: one with `@ECHO OFF`,
  the hook and `:NPEND`). Skipped: no FAT partition, no `COMMAND.COM` (not
  DOS), Windows 95/98 (`MSDOS.SYS` text with `[Options]` and no `BootGUI=0`:
  it boots into Windows), anything not `.vhd` (CD images). Refused while
  `/tmp/CORENAME` is AO486 (a mounted disk must not change under the core).
  `--dry-run` mounts read-only and only says what it would do.
  `ao486_netplay_uninstall.sh` (= `--uninstall`) does `NPMENU /UNINSTALL` on
  each. The game shortcuts of those disks are copied to `_Netplay/_DOS Games`
  (section 1.1; `--menu-root` for tests).
- **Uninstall** (`A:\UNINSTAL` = `NPMENU /UNINSTALL`; `A:\UNINSTALL` works too,
  DOS cuts the name to eight letters): takes the three netplay lines out of
  `C:\AUTOEXEC.BAT`; when the rest is the backup line for line, the backup is
  copied back byte for byte, else only those lines go and later changes stay.
  Then `AUTOEXEC.NPB`, `C:\NP.BAT` and every file in `C:\NETPLAY` (and the
  folder) are deleted. Not a batch file in `C:\NETPLAY` (it would delete
  itself while DOS reads it); from C: it is `C:\NETPLAY\NPMENU /UNINSTALL`.
- **The menu**: the games of `GAMES.INI` (users add their own) found on the
  hard disks (fixed disks only, three folders deep, not WINDOWS, DOS, NETPLAY,
  MISTER, DRIVERS, UTIL): ready first, then found but missing files (named,
  e.g. FastDoom without DOOM.EXE/IPXSETUP.EXE), then (Tab hides them) the
  supported ones not on the disks. Types: `ipx` (the menu sets players, mode
  and skill on the game's own IPX starter, `args=` with %N %M %S), `program`
  (starts it, shows how its own menus set up network play), `fpu` (listed, not
  started: the ao486 has no FPU). A start writes `RUN.BAT` (drive, folder, the
  program or `CALL` of a .BAT, back to C:\) and leaves; the menu comes back
  after the game.
- **The room in the menu**: every menu sends an IPX broadcast on socket 4E50h
  once a second (`NPLB`, version 1, state 0 = in the menu / 1 = starting a game,
  name, game, arguments); a peer is shown until 5 s of silence, one who
  started a game for 60 s or until it is back in its menu. When the other
  player starts a game that is ready here, J follows with the same arguments.
  The name is `PLAYER-xxxx` (the MAC's last two bytes) until F2 sets one
  (`NETPLAY.CFG`).
- **Tests (T3e-m)**: `qemu_test.sh <DOS disk image> <work dir>` in the np-qemu
  image (two QEMU PCs with ne2k_isa on one socket network, the screen read from
  VGA text memory): install (hook before the game start, backup, `:NPEND`),
  card off (boot as before, no question), card on without a key (the question,
  the countdown, single player after 8-13 s, no menu), card on at IRQ 10 with
  `1` (drivers loaded once, IRQ found, a fake Heretic listed, NP again loads
  nothing), two PCs (online by Down+Enter and by `O`; each sees the other, A
  starts Heretic deathmatch, B follows with J, both fake IPXSETUPs get
  `-nodes 2 -deathmatch -skill 3`), uninstall by `A:\UNINSTALL` (AUTOEXEC.BAT
  is the old one again, C:\NETPLAY, NP.BAT and the backup gone; with a line
  added after the install only the netplay lines go). Doom itself over NPIPX in QEMU: the
  shareware reaches E1M1 with two players. On hardware: Doom with NPIPX
  between two MiSTers through the server (2026-11-17).

### 15.6 Rooms of up to eight (the server as the switch, ao486 only)

Only ao486 rooms; every other core keeps host and join, PEER, hole punching
and the relay exactly as before (section 7). The server's key is checked as
for every REG.

- **Server** (`server/ethswitch.go`): a REG with core `AO486` opens or joins a
  switch room. The answer is `OK <role> switch <room>`; no PEER follows (no
  hole punching: everything goes through the server). Up to 8 members; a ninth
  gets "room is full" (by room) or is not matched (by `*`). Join `*` takes the
  oldest AO486 room with a live member and a place ("N rooms … pick one" when
  there are several). A host that registers its room again from a new socket
  (its link started over) keeps it; another core's REG for an ao486 room id,
  or the other way round, is refused.
- **The link:** the server is each member's other side of NPE1 (15.4): every
  HELLO from a member is answered with the server's own id for that member
  (so the member's keepalive is the server's too); a member is connected when
  its HELLO names that id. FRAME only from a connected member with its ids,
  14–1536 bytes. Switching: the source address is learned (at most 256 per
  room, then learning starts over); a unicast to a learned address goes to
  that member only (to the sender itself: nowhere), a broadcast, multicast or
  unknown address to all other connected members.
- **Members** leave by BYE or after 15 s of silence; whenever members come or
  go, all get `NPS1 ROOM <count> <names in order of arrival, ", ">`. The room
  closes when the last member is gone (not when the host leaves); the server's
  list shows the first member as the room's host and the others as joined.
- **Main:** on `switch` the link's other side is the server ("network linked
  with the room (through the server)"); `ROOM` shows as "Netplay: N in the
  room: names". The host keeps its room id while the core runs (a new socket
  after a lost link registers the same room). A join alone in the room for
  10 s ("alone in the room, looking again") pairs from the start, so it finds
  the host's new room after the host loaded the core again. With `peer=`
  nothing changes (two MiSTers, direct).
- **DOS side:** nothing changes: NPIPX broadcasts to all and takes packets from
  anyone (15.5); Doom: `IPXSETUP -nodes 3` or `4`.
- **Tests:** `server/ethswitch_test.go` (three members: no frame before the
  handshake, broadcast to the other two, unicast to the learned member only,
  unknown to all, wrong id and runts dropped; eight fit, the ninth not; the
  host leaving keeps the room and tells the seven; the last leaving closes it;
  a host on a new socket keeps its room; other cores unchanged; wrong key
  refused). T3e-u through the real server: `NP_AO486_PLAYERS=3` (each of
  three gets at least 150 frames from each other, the names of all three),
  two players (linked with the room, never direct), Netplay off and on for
  host and join, and `NP_AO486_RELOAD=1` (the host's Main starts over with a
  new room, the join finds it and frames flow).

## 16. Satellaview broadcast (in progress, branches `satellaview`: step A on hardware (the town showed a SatData welcome text, seed 14); step B on hardware; step C, the town and the admin page, in tests)

The goal is a BS-X town that a server broadcasts (ROADMAP 6,
`research/satellaview-lobby-design.md`). Step A: the SNES core's receiver takes
its broadcast from Main instead of the built-in table, and Main reads it from
SatData files, the format Snes9x and bsnes-plus read. This is not netplay:
SNES netplay still refuses BS-X (10).

### 16.1 The receiver's queues (normative, `rtl/chip/BSX/BSX_BS.vhd`)

- **Off (feed off, Main has no broadcast):** exactly as upstream: the
  built-in broadcast (`bsx121-124.mif`) on channels 0x121–0x124, the time on
  channel 0.
- **On:** every channel except 0 comes from a queue per stream (stream 1:
  `$2188–$218D`, stream 2: `$218E–$2193`), 128 frames of 23 bytes (a status
  byte and 22 data bytes) in block RAM. Channel 0 stays the core's time.
- **A channel write** (`$2189`/`$218F`) empties that stream's queue and counts
  its generation up (8 bits).
- **Main's frames** arrive as one batch: a start (stream, generation), then
  bytes. A batch whose generation is not the stream's, or for channel 0, is
  dropped. So are frames while 128 are in use; a part of a frame at the end is
  dropped.
- **Reads:**
  - `$218A`/`$2190`: the frames whose status has not been read, at most 127.
    It reads 0 if either latch is off.
  - `$218B`/`$2191` (status latch on): the status byte of the next frame. The
    read ORs it into `$218D`/`$2193` and moves to the next frame. An empty
    queue reads 0.
  - `$218C`/`$2192` (data latch on): the next data byte; after 22 the next
    frame. With no frame it reads `$FF`, as Snes9x does at the end of a file.
  - The status reader and the data reader are independent. The BIOS reads
    all statuses of a batch first, then all the data (BIOS rom `0x430B`), as
    Snes9x allows. A reader that moved the data on with the status would lose
    data with the BIOS; T2x and T3x read in both orders.
- **Main's view:** each stream's channel, generation and free frames:
  128 − the larger lag of the status and the data reader.

- **PSRAM and memory pack writes (`rtl/chip/BSX/BSXMap.vhd`):** no read pulse
  (`ROM_OE_N`) in the clock of a write pulse (`ROM_WE_N`). Both followed
  `SYSCLKF_CE`, and `sdram.sv` lets a read edge cancel a write edge in the same
  clock, so every CPU write to PSRAM (a downloaded file, "Error 21" on the
  MiSTer) and to the memory pack was lost (upstream; nothing downloaded to
  PSRAM before). `snes_sim`'s memory does the same as `sdram.sv` and says so
  ("sdram: write ... lost").

### 16.2 The paths between the core and Main (`SNES.sv`, `rtl/hps_ext.v`)

- **`BSX_GET` (0x50) reads 4 words:** `{feed on, 0, channel 1}`,
  `{generation 1, free 1}`, `{0, channel 2}`, `{generation 2, free 2}`.
- **`BSX_SET` (0x51):** one word, bit 0 = feed on.
- **Frames:** a download with index 5, during play and without a reset (as the
  MSU audio). Word 0 is `{generation, 7'd0, stream}`, then the bytes, low byte
  first.
- The receiver runs on `clk_emu`, Main's pulses come on `clk_sys`. This is
  safe because the emulated clock only stops for netplay, which refuses BS-X.

### 16.3 Main (`support/snes/bsx.cpp`, `bsx_feed.cpp`)

- **When:** a BS-X game is loaded (a `.bs` file, or `bsx_bios.rom` whose header
  says "Satellaview BS-X"). Main then looks for `BSX0124-0.bin` (the channel
  map) in `<folder of the file>/SatData`, then `games/SNES/SatData`, and with
  `bsx=server` also asks the server (16.4).
- **Pace:** Main hands each stream at most 200 frames a second (a budget that
  grows with the time, at most 16 frames ahead), as a broadcast comes at its
  own pace. Filled as fast as the BIOS read (or at 1000 a second) a downloaded
  program often did not start on the MiSTer: the BIOS hung in its sound
  handshake before the program (`$FE` to the APU, waiting for `$BBAA` at
  `$80:BC99`) and showed no "Receiving" animation (found 2026-11-22 with the
  debug log and the core's score watch on the BIOS's WRAM; 3 of 3 then).
  A running program's fast range: stream 2 on channels `$3000-$3FFE` gets
  frames as fast as the queue takes them (the pace only matters before a
  program starts; the BIOS uses stream 1); see the fast channels below.
  Debug: with `/media/fat/bsx_debug` Main logs channels, packets and versions
  to `/tmp/bsx.log`.
- **Found:** the feed goes on, and Main polls every 2 ms. Not found, or another
  game: the feed goes off. If the core shows the feed off while Main has a
  broadcast (the core was reloaded), Main turns it on again.
- **Per stream:** the channel's files `BSXhhhh-0.bin`, `-1.bin`, … in order.
  After the last one (a missing number) it goes back to file 0. A channel with
  no file 0 is asked again after 1 s.
- **Frames:** each file is one packet, cut into 22-byte frames padded with
  `$FF`. The first frame gets status 0x10 and the last 0x80, as Snes9x.
  Batches are at most the free frames.
- **Between packets:** a new packet on a stream waits until the previous one
  has been read (the queue is empty), plus 20 ms. fullsnes: no new fragments
  on a channel for at least 1/60 s after a packet's end.
- **Resets:** a new channel or generation (the BIOS changed channel, or the
  core was reset) starts from file 0.

### 16.4 The server's broadcast (step B; `server/bsx.go`, `bsx_wire.go`, Main `support/snes/bsx_net.cpp`)

- **Server, `GET /bsx?key=<key>&v=<version>`** on the game list's TCP port,
  the same key. 403 for a wrong key, 404 with `bsx=off` in
  `netplay-server.ini`, 304 when `v` is the current version, else 200 with the
  whole broadcast. Header `X-BSX-Version`.
- **Body:** `"BSX1"`, version (u32, never 0), number of files (u16), then per
  file the logical channel (u16), the packet number (u16), the length (u32)
  and the bytes; little-endian. The files are SatData packet files.
- **What the server sends:** the files in `<bsx_dir>/SatData` (default
  `bsx/SatData` next to the ini; `BSXhhhh-N.bin`, as SatellaWave exports them)
  when it has a channel map, at most 64 KiB per file and 4 MiB in all; else a
  town it makes: the welcome text `bsx_welcome=` and one building ("Netplay
  Center"). The version is a hash of the files. The made town has two ids
  (`bsxIDs`): the directory's (town status byte 2, the directory's first
  byte) follows everything but the town status, and the town status's (byte
  1) follows the town status, which names the directory's id, so it changes
  with it (with the rest the same, always). The BIOS reads the town status
  every 2 s: a new one with the same directory id it takes as it is (the
  people, the music); a new directory id makes it reload the town (St.GIGA's
  "The program is about to begin", then the player back in front of Home);
  byte 2 alone it never looks at (tried in Mesen 2026-11-24).
- **The hold** (`bsx_hold.go`, `bsx_hold=` minutes, default 15, at most 120;
  0: none): a player's directory and files change at most every `bsx_hold`
  minutes, so text that changes on its own (the radio's song, who is in town,
  the scores, the board, the boss, the news) no longer reloads the town each
  time. At once when the rooms change (id, state, core, host, game, join: the
  matchmaker), the server's games, `town.json`, the day (a file shows only on
  its day), a program or a radio station going on or off the air (its hours;
  a new song does not), or after any change on the admin page. The town status is never
  held (the people in town come and go quietly). Per player (card and name),
  as the Member Office is theirs; in memory only, at most 256 players (the
  least lately asking go first), one not asking for an hour forgotten.
  `netplay-server -export-bsx DIR` writes the broadcast as SatData files.
- **The formats** (made town) are SatellaWave's export, rewritten in Go (MIT,
  LuigiBlood): channel map `BSX0124-0.bin` ("SF", services, a checksum, 13
  bytes per channel; services in order of first use; at most 1485 bytes),
  message (CP932 text, `\r` for a new line, at most 99 characters, a 0),
  town status (ids, radio/APU, 64 person flags, fountain and season, file ids),
  directory (folders with a 20-byte name, a message, purpose, type, id and face;
  no files or expansions in step B). Each channel's data is packets of at most
  32768 bytes after a 10-byte header (data group 0, number, size = data + 5,
  1, count, offset). Logical channels as the core's built-in broadcast: message
  0x121, directory 0x122, town status 0x123; programs of service 0x0101:
  message 4, town 5, directory 6, time 8 (logical channel 0). Text: printable
  ASCII is kept, accented Latin letters lose the accent, the rest is dropped.
- **Main, netplay.ini `bsx=`:** `server` (the default with `server=`), `sd`
  (the default without), `off` (the core's built-in broadcast only). netplay
  does not run for BS-X games, so `bsx.cpp` reads the file itself
  (`netplay_bsx_source`). `bsx_keep=on` keeps the broadcast list's programs
  on the card (16.8); off (the default) they are a broadcast, in memory only.
- **Main's fetch:** its own thread asks every 30 s with the version it has
  and keeps the newest broadcast in memory; it touches only its socket and that
  store. Until the first broadcast has arrived the feed reads SatData if there
  is one (else the core keeps its own); then it switches to the server's for
  the rest of the game. Waits are cut into 200 ms steps, so a game or core
  change does not wait for a slow server. Everything received is checked
  (lengths, count, version) before it replaces the store.

### 16.5 The town and the admin page (step C; `server/bsx_town.go`, `admin.go`)

- **The town:** `bsx/town.json` (next to the ini): the source (`town`, or
  `satdata`: `bsx/SatData` as it is), the welcome text, up to 32 buildings
  (which building, name, message, face, shop), the people (64 flags), season
  and month, with SatellaWave's names for the numbers. `{rooms}` becomes the
  open rooms ("Alex hosts F-Zero. Bo and Cy play Contra."; names only with
  `public_page=yes`, else "Someone"), `{players}` their number; both are filled
  in on every `/bsx` (with `{games}`, the games the server hands out per core, "NES: Contra. SNES: F-Zero."), so the broadcast's version and the town's id change when a
  room opens. Without `town.json` it is as in 16.4.
- **News** (`server/bsx_feed.go`, ROADMAP step D): RSS 2.0 and Atom feeds the
  admin adds (`bsx/feeds.json`, at most 50), fetched every 30 minutes (at most
  once per 15 minutes per feed, with If-None-Match/If-Modified-Since), the 10
  newest items kept. `{news}` is the 3 newest approved headlines of all feeds
  ("Name: headline."), `{news:Name}` the 3 newest of one feed, `{latest}` the
  newest one; HTML entities in titles are decoded, a headline is cut at 80
  characters. A feed can need approval: its new headlines wait on the admin page.
  The admin pastes an ordinary address and the server finds the feed: a YouTube
  page's channel id (`/feeds/videos.xml?channel_id=`), a GitHub project
  (`releases.atom`, or `commits.atom` when it has no releases), a subreddit (`/.rss`), a Bluesky profile (`/rss`), a page's
  `<link rel="alternate">`, else `/feed`, `/rss`, `/atom.xml`, `/index.xml`.
  **Fetching** is http and https only, never to an address on this computer or
  the home network (loopback, private, link-local, unspecified, multicast;
  checked on the address actually dialled, after DNS and every redirect), at
  most 1 MB, 10 s and 3 redirects; no proxy. Shown are the titles, the feed's
  name and, in a building's list, an item's summary after its headline (cut to
  the file description's 150 bytes, see below): from the item's text (RSS `description`,
  Atom `media:description` as YouTube has, `summary`, `content`) with no HTML,
  links, hashtags or @handles, at most 400 characters; since a video's
  description mostly opens with offers and thanks, it is the chapter titles
  (two or more lines that start with a timestamp), else the longest paragraph
  with no link that reads as a sentence and is not an offer or thanks
  (codes, affiliate, Patreon, Discord, subscribe, "support the channel", thank
  you), else the whole text.
- **Webhooks** (`server/bsx_hook.go`, ROADMAP step D): news sent to the
  server instead of fetched. The admin adds one on the News tab (a name, the
  kind, "Approve each headline first", on by default); it is a source in
  `feeds.json` (written 0600, counted in the 50) with an address of its own,
  `/hook/<32 hex digits>`, and a key (64 hex digits), both on its card with
  how to use them (for a generic one a signed `curl` example), its last
  call, the last call turned away and "Send a test". **Every call is
  signed:** a POST whose body's HMAC-SHA256 with the key is in
  `X-Hub-Signature-256: sha256=<hex>`, as GitHub signs; the key itself is
  never taken (the server speaks plain HTTP: a key in a header or the address
  could be read on the way). **Generic:** JSON `{"title", "text"}` (`content`
  or `message` for the text; without a title the text's first line), a form
  with title and text, or plain text. **GitHub:** the key is GitHub's Secret;
  a release published (not a draft) gives "repo tag: name" with the release
  notes as its text, a push with commits "repo branch: first line (and N
  more)" with the commits' first lines; a ping is answered `pong`; other
  events are ignored; the form content type (`payload=`) works too. **A body
  the webhook has had** (GitHub's redelivery, a resend, or a call captured
  on the way and played again under any delivery id) is one headline: the
  last 256 bodies are remembered in `feeds.json`, also over a restart. The
  10 newest shown or decided and the 10 newest waiting for the admin are
  kept (waiting ones never push out the shown), approved as a feed's, in
  `{news}`, `{news:Name}`, `{latest}` and the News list. **Safety:** the
  only part of the server reached from the internet without the players'
  key, and neither key opens the other's door: only POST; an unknown
  address, a GET and a missing or wrong signature answer 404 and say
  nothing (a call turned away goes on the card, in the server's log and in
  the admin's `audit.log`, once a minute per webhook). No lockout: a sender
  such as GitHub is shared, and anyone could get it locked out by pointing
  their own webhooks at wrong addresses here (the address has 128 random
  bits, the key 256); a sender locked out of the players' requests still
  delivers. The body has to be read before its signature can be checked, so
  at most 8 bodies are read at once (2 per webhook; 503 when full), each at
  most 1 MB (413; a GitHub push with many commits is more than 64 KB) within
  20 s. At most 30 new headlines a minute per webhook (429; a ping, an
  ignored event and a body it has had do not count, and its last call is
  written at most once a minute). The text is cleaned as a feed's (no HTML
  or links, a title at most 200 characters, a text at most 6000). Remove
  ends the address and writes `feeds.json` twice, so neither it nor its
  `.bak` (nor a later backup zip) holds the key. Nothing is fetched for a
  webhook.
- **The viewer's look:** a newspaper: cream paper, dark ink; a page's headline
  in red 8x16 letters (its first line; tiles made when the page opens), the
  source and day in grey, a thin rule before the text; a magazine's page ends
  with a rule and the next page's title ("X: next - ...", the last "B: back
  to the contents"). Line attributes: 0 text, 1 red, 2 grey, 3 a rule, 4 and
  5 the headline's halves. The running head and the buttons' rows have BG3's
  priority (mode 1, `$2105` bit 3), so a picture scrolling up stays under
  them. Red headings otherwise; the
  top row a red band with the running head (a magazine's name or the
  document's source and day, the page's number, `^` at its end when there is
  more above), the two bottom rows a dark band with the buttons (`v` at its
  end when there is more below). On an article's page the text and the
  picture are 4 lines lower than the rows, a margin under the red band: HDMA
  channel 6 sets BG3's vertical scroll per line (lines 8-11 show the empty
  row 25, lines 12-207 the rows 1-24 four lines down, the bands as they are),
  BG1's scroll is 4 lines lower too; the NMI turns it on only on a text page,
  and off beside the pictures' DMAs. The admin page's preview draws the same. A magazine's contents: the masthead (its name in
  8x16 letters on the red band, the line under it), a double rule, per page
  its number, title and first line of text in grey, the one picked on the red
  band. The slides on a dark screen. The font is in VRAM twice (plain, and on
  a band: plane 1 full) with a thin and a double rule after it; the colours
  are two sets for BG3's palettes 0-3 (paper, dark), set by the NMI.
- **The viewer** (`server/bsxview/viewer.s`, ca65; `build.sh` makes
  `server/bsx_viewer.bin`, embedded; ROADMAP 6K I1-I5): picking a line with a
  text ("download") gets a small SNES program into PSRAM. A magazine (two
  pages or more) starts on its contents: its title and the line under it, each
  page's title, the one picked in yellow with `>`; Up/Down pick (L/R a
  screen), A reads it, B or Start the town. On a magazine's page B goes back
  to the contents and X to the next page (round). As an article: the
  picture above (at most 224x128), the title in yellow, the source or category
  and day, the text (at most 6000 characters, 700 lines of 28); Up/Down a line,
  Left/Right or L/R a page, Y the slides when there are any, B or Start back to
  the town. As slides: one picture full screen (at most 256x192, centred in
  rows 0-23), its caption (2 lines of 28) under it, its number and the
  buttons; Left/Right or L/R the one before or after (round), A on by
  themselves or not (only when the document has seconds), B back to the text
  (to the town when the document is a slideshow), Start the town; the
  transition fades, mosaics (BG1, 15 steps) or cuts. A slideshow document
  starts on the slides, dark with "Loading..." until the first is there.
  Buttons held when it starts count only when let go. The town again: the
  BIOS's warm reboot hook (`jml $105C3C`, to Home with the welcome message, no
  intro), after `$FF` to the memory pack (`$C0:0000`, reset to reading: the
  BIOS's download leaves its flash in the vendor info mode `$75`, which
  answers `$7Fxx/$FFxx` with the vendor table) and stream 2 to channel 0.
  The text is ASCII and Latin-1 (`$A0-$FF`: å ä ö é ü ñ and the rest of ISO
  8859-1, ROADMAP 6K I5): the font has 191 glyphs (Lat15-VGA8, public domain,
  `bsxview/font.py`); other letters are folded as for the BIOS (`viewChars`).
  The file is LoROM at `$80:8000`: code and font, the document at `$B000`
  (`"NPD3"`, the number of pages (at most 40), the mode (0 article, 1
  slideshow), seconds a slide (0: by hand), the transition (0 fade, 1 mosaic,
  2 cut), 8 bytes (an article's own colours: byte 8 set and the text's 16
  colours, BG3 palettes 0-3, at `$B1E0`; else 0), then per page 12 bytes: its first line, its lines, the
  channel of the picture above its text, its first slide's channel (slide n
  on that + n), the number of slides (at most 60), the rows of the picture,
  2 bytes 0), the text at `$B200` (`"NPTV"`, 16-bit line count, per line an
  attribute byte and 28 characters; a magazine's lines 0 and 1 are its
  title and the line under it; a page's picture rows and one more are
  empty; at most 700 lines in all, the page that runs out cut with "...",
  pages after it left out), the BS-X header at `$FFB0` (maker `NP`, 65816 code, title = the
  first 16 characters of the headline, the day, LoROM, `$FFD9` = `$80`, `$33`,
  checksum and complement over the 32 KiB with `$FFB0-$FFDF` as 0) and the
  vectors. It is sent as two fragments on the file's channel: from the code
  to the end of the text at 0 (the space between included), the header and
  vectors at `$7FB0`; the first is at least `$4000` bytes (about 3 s at
  Main's pace). Black screens after a download are the BIOS waiting in
  its sound handshake before it starts the program (`$80:BC99`, `$FE` to
  `$2140`, waiting for `$BBAA`): the sound driver does not answer when the
  download ends soon after the button that started it (seen in Mesen, which
  sends 1000 frames a second, depending only on when A was pressed; the APU
  ports had a sound command, `$C8`). On the MiSTer at Main's pace the
  viewer's file (from 11 KB) takes 2.5 s or more and starts every time; three
  fragments (the code, the document with the text, the header: 4 KB) left the
  screen black.
  The directory's size is `$8000` (with the sum of the fragments the BIOS
  fails with "Error 21"), target PSRAM and autostart yes.
- **Pictures** (`server/bsx_pic.go`, ROADMAP 6K I2): a JPEG or PNG, black bars
  cut, scaled to fit the size keeping its shape (multiples of 8), 7 palettes
  of 15 colours (the tiles grouped by mean colour, then 8 rounds of a palette
  per group by median cut and each tile to the palette that shows it with the
  least error), Floyd-Steinberg dithered with each tile's palette, identical
  tiles once (at most 895). The block: `"NPI2"`, width and height in tiles,
  16-bit tile count, palettes, its number, the count, 5 bytes 0, the caption
  (2 x 28 characters) at 16, the palettes (16 colours each, colour 0 unused;
  BG palettes 1..) at 72, the map (tile 1.. | palette << 10), the 4bpp tiles.
  The viewer receives it into WRAM (`$7E:8000` the picture above the text,
  `$7F:0000` and `$7F:8000` the slides: the next one comes while the current
  shows) and copies it by DMA from there (a DMA straight from PSRAM gave a
  black screen on the MiSTer); BG1 map `$1400` (32x64, scrolling with the
  text), tiles `$2000` (tile 0 empty), the text on BG3 (palettes 0-2).
- **Fast channels** (`server/bsx_fast.go`): a document's pictures are not in
  the broadcast. Each is one packet on a channel of its own in `$3000-$3EFF`,
  a document's in a row; the channels follow a name (an article's id and its
  change count, a feed item's id) or the contents, so the same pictures keep
  them from one broadcast to the next; a group unused for 2 hours gives its
  channels away, at most 64 MB are held (the least recently used go). `GET
  /bsx/ch?key=<key>&lci=<channel>` answers the channel's file in the `/bsx`
  body's format (version 1), 404 for none; with `&more=1` also the channels
  after it in its group (at most 16, until about 256 KB: a program's parts,
  which it asks for one after the other, in one connection instead of one
  each). `-export-bsx` also writes them
  (for an emulator). The viewer reads stream 2 once a frame, the count once
  (Mesen starts the packet again when it is read with its queue empty).
- **Main and the fast channels** (`support/snes/bsx_net.cpp`, `bsx.cpp`): a
  stream-2 channel in `$3000-$3FFE` gets frames without the pace. A file the
  broadcast lacks on `$3000-$3EFF` is fetched from `/bsx/ch` on BsxNet's
  thread (before the next broadcast poll; with `&name=` and the member's
  `t=` as the live channels: a server that needs a member card refuses a
  request without, and the arena counts a player in from its parts), with
  `&more=1`: every fast channel in the answer is held, so the next parts are
  there when the program asks for them; then the feed tries again at once
  (`BsxFeed::kick`). The newest 64 are held and forgotten when the broadcast
  changes; one the server lacks is asked again after 3 s at the earliest.
- **Who is in town** (ROADMAP 6G G3): Main's `GET /bsx` carries `&name=` (the
  player's name, as for votes); the server counts a MiSTer for 75 s after its
  fetch. `{online}`: "Alex, Bo and Cy are in town." (the first five and "and
  N more"; without a public page "3 MiSTers are in town."; nobody: "Nobody
  else is in town."). The town's option "people follow the players" shows as
  many of the ticked people as MiSTers are in town.
- **The radio** (`server/bsx_radio.go`, Main `support/snes/bsx_radio.cpp`,
  ROADMAP 6K I7; no core change): a library of MP3 songs (MPEG 1/2/2.5 layer
  III; uploads by dropping files, each once by content hash in `bsx/radio/`;
  title and artist from ID3 and editable; deleting one takes it off every
  station) and up to 8 stations. **Other formats** (`server/bsx_radio_convert.go`,
  ROADMAP 6K I8) become an MP3 once, when they are added, with programs the
  server finds on its PATH or next to its own program: modules (mod, xm, s3m,
  it, mptm and the rest libopenmpt plays) with `openmpt123` (44.1 kHz stereo,
  at most 20 minutes), sid with `sidplayfp` (the default tune, 3 minutes:
  the file has no length), wav as it is, then `lame` (128 kbit/s CBR, or
  `ffmpeg` without it); ogg, flac, m4a, opus and aac with `ffmpeg` straight to
  MP3; game music with `ffmpeg` built with libgme (Game Music Emu; the server
  asks `ffmpeg -demuxers` once at its start): SNES (spc), NES (nsf, nsfe), Game
  Boy (gbs), Sega (vgm, vgz, gym), PC Engine (hes), MSX (kss), Spectrum/CPC
  (ay) and Atari (sap), for an SPC as long as its ID666 tag says (its seconds
  and fade, in the text form), else 3 minutes (a file of several tunes gives
  its first). The title comes from the original: a module's name in its header (MOD,
  XM, S3M, IT/MPTM), a SID's name and author, an SPC's song, artist and game
  ("Wind Scene", "Yasunori Mitsuda (Chrono Trigger)"; the game for the title
  without a song name), an NSF's and a GBS's title and author (else the
  file's name). A song is
  one by its original's hash; the original is kept in `bsx/radio/src/` (for
  the music player's data later) and goes with its MP3. Each program runs
  without a shell, on files with names the server made, in a folder of its
  own, for at most 3 minutes (what it started is waited for 2 s at most); a
  program that fails gives its last words; a format with no program here
  says which is missing. **Modules and wav need no program:** without
  `openmpt123` (with `lame` or `ffmpeg`) or an encoder, the server's built-in
  converter makes them (`server/bsx_radio_builtin.go`, `radio_conv.wasm`):
  libopenmpt 0.8.10 and LAME 3.100 compiled to WebAssembly
  (`server/radiowasm/build.sh`: Emscripten 4.0.10 in Docker, the sources
  checked by sha256; their licences in `server/THIRD-PARTY.txt`), run with
  wazero (pure Go, in every build of the server). The same MP3 (44.1 kHz
  stereo, 128 kbit/s CBR, a module at most 20 minutes); a wav of 8, 16, 24 or
  32 bits or 32-bit float, mono or stereo, 8000 to 48000 Hz. Each file gets an
  instance of its own (at most 512 MB of memory); a file libopenmpt cannot
  read stops only that one (an error, never a crash). wazero compiles it on
  x86-64 and ARM64 (tens of times faster than the music); on 32-bit ARM it
  interprets it, so a file there may take 30 minutes and the admin page says
  that `openmpt123` and `lame` make it fast. The programs, when there, go
  first. The admin page says what this server takes, what is missing and how
  to install it (`sudo apt install openmpt123 sidplayfp lame ffmpeg`; on
  Windows the .exe files in the server's folder), and the song inputs accept
  those formats. The stations are each a list of library songs that can be
  unticked (kept on the list, skipped), reordered or shuffled (a new order
  each round, seeded with the station and the round, so it is the same
  everywhere); `bsx/radio.json`. All on one clock from the radio's epoch: a
  station plays its ticked songs round and round, so everyone tuned in hears
  the same; a stream follows a change to the list at the next song. Times on
  the air (admin: Always, or rows of weekdays with a start and an end in the
  server's time zone; an end at or before the start runs past midnight):
  each time starts the list from its first song (the block's start is the
  clock); off the air `/bsx/radio` answers 404, a stream ends with its block,
  the live packet's station has "on" 2 with "OFF AIR" and "Back Tue 18:00."
  as title and artist (the viewer shows them and A says "OFF THE AIR NOW."),
  `{radio}` "The radio is off the air until Tue 18:00." Main gives the town
  its music back when no sound has come for 4 s. The admin page shows each
  station's song, its time and a bar, counted on in the page every second
  from `GET /admin/radio/now` (JSON per station: `ID`, `On`, `Now`, `Song`,
  `Ms`, `Len`), asked again at the song's end and every 15 s, the song
  playing marked in the station's list.
  `GET /bsx/radio?key&st=N` sends the station's MP3 frames from the one
  playing now, 3 s ahead of the clock and then at its pace, song after song
  (6 hours at most; 3 streams an address, 48 in all).
  **Modules as modules** (`server/bsx_radio_modules.go`, Main
  `bsx_radio.cpp`; `research/moddar-utan-mp3.md`): a module (the formats
  above) that libxmp 4.7.4 reads is a song of its own, never an MP3: its file
  as it came in `bsx/radio/<16 hex of its sha1>.xmp` (`module` in
  `radio.json`), its length libxmp's (one pass, the server's libxmp in
  `radio_conv.wasm`, built as Main's: no depackers, no ProWizard, the UNIC
  change of `Main_MiSTer/lib/libxmp/README.txt`), its title its own name (else
  the file's). It is added at once, no queue; one libxmp does not read is made
  into an MP3 as before. `GET /bsx/radio?...&v=2` (Main asks so) sends
  records: `NPA2`, then per record 4 bytes of kind, its length (LE 32) and
  the bytes: `MP3 ` MP3 frames (8 a record), `MOD ` a module: from where in it
  and how long to play (ms, LE 32 each), its file's name (LE 16 and the
  name), the module. The clock goes on by the time played, so a `MOD `
  record is sent once and the next record when the clock is 3 s from it.
  Without `v=2` (an older Main) a module's time is silent MPEG-1 layer III
  frames (128 kbit/s, 44.1 kHz, mono, the header and nothing in it): it keeps
  the clock and hears nothing. `/bsx/radio/at` says `mod` in place of
  `rows` for a module song. Main (libxmp in `lib/libxmp`, a static library
  like BearSSL; 44.1 kHz stereo) decodes all MP3 before a module, then plays
  it from where the record says (`xmp_seek_time`) for exactly its time into
  the ring: silence after an end that comes early (libxmp's first loop is the
  end), cut at one that comes late; one libxmp cannot play is silence for its
  time. Its tracker rows are made as each row starts (`xmp_get_frame_info`):
  the same 8 + 5 a channel bytes as the server's rows (time in the song,
  order, pattern, row; per channel the note with C-0 = 1 (libxmp's less 36
  for Protracker modules, 12 for Fasttracker and Scream Tracker 3, 0 for
  Impulse Tracker), 253/254/255 fade/cut/off, the instrument, the volume
  0-64 or 255 none, the command as the tracker shows it (Scream Tracker 3 and
  Impulse Tracker by their letters, else 0-9 and A-Z) and its parameter), in
  one of two slots (the module before still sounds while the next is made),
  and `$3F51`-`$3F60` take them for a `mod` song. A record of more than 16 MB
  ends the stream's records (the rest is skipped); an older server's raw MP3
  (no `NPA2`) plays as before. **For the music player**
  (ROADMAP 6K I9, `research/musikspelaren.md`):
  - The stream's answer has `X-Radio-At`: the station's clock (unix ms) at its first frame. Every frame after it follows on, so the samples since it say where the music is.
  - `GET /bsx/radio/at?key&st=N&t=<unix ms>` answers the song playing then, one line: `NPRS1`, its file, when it began (unix ms), its length (ms), title, artist, and `rows` or `-`. 404 when nothing plays then.
  - A module's **rows** (`server/bsx_radio_rows.go`): when a MOD, S3M, XM, IT or MPTM is added, the server follows its orders and patterns with their speed and tempo and the commands that change them or jump:
    - MOD and XM: Fxx, Bxx, Dxx (decimal), E6x loops and EEx delays.
    - S3M and IT: Axx, Txx (IT's slides), Bxx, Cxx (S3M decimal), SBx, SEx and IT's S6x.
    - A missing pattern plays as an empty one.
    - It stops where the song would start again (a row played before, outside a loop) or after 20 minutes.
    - The rows are kept as `bsx/radio/src/<song>.rows` only when their end is within 1% of the MP3's length (never wrong notes; the log says when not).
    - The format: "NPMR", the channels (u8), 3 bytes, the rows (u32 LE), then per row its start in ms (u32), order, pattern, row (u8 each), a byte, and per channel 5 bytes: note (1 = C-0 … 120; ProTracker's periods as C-1 … B-3; 253 fade, 254 cut, 255 off), instrument, volume (0-64, 255 none), command (the tracker's letter or digit, 0 none) and its parameter.
    - `GET /bsx/radio/rows?key&file=<song>` serves them (404 without; a file name of the library only). Main: a BS-X game with
  the server's broadcast turns the core's MSU-1 on; track `$F001-$F0FF` is the
  radio (`$F000` + station): Main reports it mounted with size `$FFFFF000`,
  streams the station (`http_stream`, HTTP/1.0), decodes it (dr_mp3, public
  domain/MIT-0, `lib/dr_mp3`), resamples to 44.1 kHz stereo and gives the
  sectors from a 6 s ring ("MSU1" and loop 0 first; silence when short; a
  seek goes on). Ten seconds without a sector request stops the stream; a
  dropped stream is asked again in 3 s. Other tracks with no `.msu` next to
  the game: missing. The viewer's radio (list "radio", document mode 6):
  the stations, the picked one's song (title, artist, m:ss, a bar of 16,
  length, next) from the live channel `$3F42` ("NPRA", 16 bytes, then 128
  per station: id, on, 2 pad, seconds in and length LE 16, name 24, title 28,
  artist 28, next 28); A writes the track (`$2004/$2005`), waits for the
  MSU-1 (`$2000` bit 6, bit 3 missing), sets the volume (`$2006`, 9 steps with
  L/R or Left/Right) and plays with repeat (`$2007 = 3`); X stops; B leaves
  and the radio plays on in the town. No "S-MSU1" at `$2002`: "NO MSU-1".
  `{radio}`: "On the radio: <title> by <artist> (<station>)." While the
  radio plays (a sector asked within 2 s) Main sets its own copy of the town
  status to sound effects only (byte 7 bits 5-4 = 1) with the town id (byte 1)
  changed so the BIOS reads it again; the admin page's Town has the town's
  music (the usual tune 3, the other 2, effects 1, silent 0). The viewer's
  document is at `$B000` and its text at `$B200` (680 lines); the first
  fragment is at least `$4000` bytes (the BIOS race in Mesen with a short
  radio file).
- **The radio's own program** (ROADMAP 6K I9, `server/bsxview/player.s`, built by `build_player.sh` into `server/bsx_player.bin`; its look drawn by `server/bsxview/radio_art.py`):
  - **"Radio"** is the one entry in the list "radio". The admin page's Radio section ("In the town") sets the radio's look in `radio.json` (`look`: none for the program, `"plain"` for the viewer's page, the radio as before). The setting holds from the next broadcast, without a restart.
  - A program of its own, downloaded to PSRAM and started as the viewer is (its file: the program from 0, at least `$4000` bytes, the header at `$7FB0`).
  - **A download of at most about 17 KB** (`bsxProgramMax`, `$4300`; a Go test keeps the program under it). With more, the BIOS jumps into the program's data instead of starting it, wherever the bytes lie. Tried in Mesen 2026-11-25 with the old program and filler: 17.5 KB in all goes, 18 KB halts at `$80:BC9C`. So the windows' map is kept in runs (unpacked into WRAM) and the narrow font as 3 x 5 rows in a word each (made tiles at the start).
  - **The look:** a player window and a playlist window in the manner of a classic desktop music player, drawn pixel by pixel in `radio_art.py`; no picture or skin of any other program.
    - The windows are a raised grey face with 1-pixel bevels. The LCDs are sunken and near black, the text and segments green.
    - The player's LCD has the play state (a triangle, a square, or nothing while tuning) and the time in seven segments with the unlit segments faintly there ("--:--" when nothing plays). Beside them are the station's name and the bit rate, "44" kHz and "STEREO" (small labels, lit while a song plays).
    - Then comes the title line, "title - artist", which runs a pixel every other frame when longer than its 26 characters (BG2, cut to its place by window 1). When no song plays, it says what goes on: waiting for the stations, tuning, stopped, no MSU-1, the station not on the server, off the air.
    - Then a 26-band analyzer of 40 pixels, each pixel row's colour by its height (green, yellow, red). A bar goes up at once and down 2 pixels a frame; its peak, a light line, holds 24 frames and falls a pixel a frame.
    - Under the LCD: the position (a groove filled to where the song is, a knob there), the buttons previous, play, stop and next with their keys under them (`<`, `A`, `X`, `>`; a button shows pressed for 10 frames), and the volume in 8 blocks (L and R).
    - The playlist window: "PLAYLIST" and "n/m" in its title, then 6 lines of the station's songs: the number, "title - artist" (16 characters) and the length, the one playing white on a blue bar and second from the top where the list allows.
    - The help line: "SELECT tracker" and "B town".
  - **The buttons:** A plays the station picked (track `$F000` + id); X stops; Left/Right pick the station before or after (round), on the air at once when the radio plays; L/R set the volume; B or Start go back to the town (the radio plays on). Without an MSU-1 only A and X do nothing.
  - **On from before:** when the MSU-1 already plays as the program starts, the station Main plays (by its id) is the one playing and picked.
  - **The screen:** mode 1.
    - BG1 has the windows (`radio_art.py`'s tiles from 288).
    - BG2 has the title line (the 8 x 8 font made 4bpp, tiles 96-286).
    - BG3 has the text.
    - The tracker uses BG1 and BG2 for its narrow text instead: BG1's map empty, BG2's title row empty, BG2 4 pixels on, the window off.
  - **Stream 2:** every packet is received into one buffer and copied to its channel's when it starts "NP" and that channel's two letters. A late frame of the channel before is dropped, not shown as another's.
    - The player asks for `$3F42` (the stations) first and every 2 s, the playlist of the station shown when it is wanted (the first stations, a new song, another station) and every 5 s, Main's `$3F50` in between, one packet at a time. One that does not come in 1.5 s is given up.
  - **A station's playlist, `$3F44` + its place** (`$3F44-$3F4B`, the server's, in Main's live range): "NPRL", the station's id, the songs in the packet (at most 64), the one playing among them (255 none), flags (1 shuffled, 2 off the air), all its songs and the first one's number (LE 16 each), the round's length in hours, minutes and seconds, a byte; then per song 40 bytes: "title - artist" (36, spaces after) and its length in seconds (LE 16), 2 bytes.
    - The songs are the round's order (shuffled the same as the stream) where the MiSTers hear it, `radioLead` (3 s) behind the clock. A station of more than 64 songs gives the 64 from 8 before the one playing.
  - **`$3F50` is Main's own** (`BsxRadio::packet`, in the feed's source, not from the server), made each time it is read. "NPRP", the station, the state (0 off, 1 tuning, 2 playing), the song's number (LE 16, another song another), the position and length in ms (LE 32), flags (bit 0: the song has tracker rows; bit 1: the fields after byte 94), a byte, 16 levels (0-32), the title and the artist (28 characters each, Latin-1 for the viewer's font, spaces after), the seconds in and the length (LE 16); then the MP3's bit rate in its last frame (LE 16), the place in the song as 0-255, a byte, and 26 levels (0-32): 124 bytes, no packet header (as `$3F42`). An older program reads the first 94 as before; with an older Main the program spreads the 16 levels over its 26 bars.
    - **The position:** the stream's `X-Radio-At` plus the samples the core has taken since (`http_stream` hands the answer's header lines on). After a dropped stream, the base before it holds while its samples still play.
    - **The song:** asked of `/bsx/radio/at` by the radio's thread when the position leaves the one known, at most once a second.
    - **The levels:** an FFT of the last 1024 samples the core took (Hann window), 16 and 26 bands from 40 Hz to 16 kHz apart by the same ratio, each the strongest of its bins, -54..0 dB as 0-32.
    - The server's times are taken only below 2^50 ms, and the position is counted signed (two streams in a row before the core played the first one's samples do not wrap it around).
  - The program shows Main's song and time while it plays (state 2, on air), else the station's song from `$3F42` without a clock.
  - **The tracker** (I9 step B): Select shows the song's pattern rows instead of the player, and back.
    - 16 rows with the playing one ninth, on a band. Per row: the row (hex), then 4 channels as `C-4 01 64 F06` (note, instrument in hex, volume 0-64, command and parameter; `...` and `..` empty, `^^^` cut, `===` off, `~~~` fade).
    - A font 4 pixels wide, drawn for the program (3 x 5 pixels), on BG1 (even columns) and BG2 (odd columns, scrolled 4 pixels): 64 columns.
    - In the radio's colours: green rows, the one playing white on the blue bar, the rows' numbers grey; the title band grey.
    - Above the rows: the title, the time, the order and pattern (hex), and per channel its number and a level of up to 6 cells.
    - Left/Right show the next 4 channels (up to 64), L/R set the volume, A/X/B/Start as in the player. Without a station playing: "No station playing"; a song without rows: "No patterns for this song"; rows not yet come: "Fetching the notes...".
    - It asks for `$3F51` + the group again and again, one packet at a time; the player's `$3F42`/`$3F50` wait until Select goes back.
  - **`$3F51-$3F60` are Main's too** (`BsxRadio::rows_packet`), channels 4g+1 to 4g+4 for `$3F51` + g:
    - "NPRW", the song's number (LE 16, as `$3F50`'s), the state (0 no rows for this song, 1 coming, 2 here), the song's channels, g, the playing row's order, pattern and row, the seconds into the song and its length (LE 16), 4 levels (0-32), the title (28), then 16 rows of 21 bytes: the row in its pattern (255: none) and per channel the rows file's 5 bytes. 384 bytes, no packet header.
    - The rows: the radio's thread asks `/bsx/radio/rows` once a song when `/bsx/radio/at` says `rows` (at most 8 MiB; "NPMR" with 1-64 channels and exactly the rows its head says, else none and not asked again for that song).
    - The playing row is the last that starts at or before the position. A channel's level is its last note in the 64 rows before at its volume (none: 64) as 0-32, falling to 0 over 0.8 s; a cut, off or fade note ends it.
- **The boss event** (`server/bsx_boss.go`, ROADMAP 6 E): the admin page's
  Events sends a boss (a name, 10-100000 HP (1000 at first), comes at a day
  and hour on the broadcast's clock (empty: now; at most a week on; `minutes`
  from now still taken), stays 1-168 hours, comes back once, every day or
  every week, a picture if wanted: 224x128 above its page). While it is in town,
  each player in a running netplay session (a playing room: host and join
  names) takes 1 HP a minute and a new high-score record 25. At 0 HP it is
  defeated (the final blow's player named); at its end it escapes. `{boss}`:
  "Mecha Kong comes Sat 20:00! ...", "Mecha Kong attacks! HP 195/300 until Mon
  19:12. Play netplay to hit it! Top: Alex 64.", "... is defeated! Dee dealt
  the final blow.", "... escaped with 998 HP left." (a day after the end: "No
  boss in town."). A building's list "boss": one line, the viewer as an
  article (its picture, the HP and a bar of 26 `#`/`-`, who hit it most). The
  news line: it comes, falls, escapes. The admin page shows its HP, the
  hitters and the picture as the SNES shows it, a test hit (10 HP as "Server")
  and removing it. Kept in `bsx/boss.json` and `bsx/boss.a.bin`.
- **A boss that comes back** (the user 2026-11-27: "reseta en boss om man
  dödat den, typ revive", "schemalagd att den spawnar varje torsdag"): its
  card's Comes back (once, every day, every week; its secrets hidden again
  each time or not; `repeat`, `hide` in `boss.json`). A repeating boss,
  defeated or escaped, is set for its next coming once 10 minutes have gone
  since and its time is over: its start a day or a week on at the same hour
  of the broadcast's clock (across summer time), as long as it stayed, all
  its HP, no hitters, its triggers again, a new fight (its revision on);
  `{boss}` adds "It comes back Thu 20:00." until then, the news line "Seraph
  Vorn comes back Thu 20:00!" then. Again (on its card while it is defeated
  or escaped): the same boss back in N minutes (0: now) for N hours (as long
  as before), its secrets hidden again or not; its look, mechanics,
  strength, pace, weakness and music stay.
- **The boss fight** (`server/bsx_battle.go`, `server/bsxview/battle.s`,
  `battle_art.py`; ROADMAP 6 E2; no core or Main change): while the boss is
  in town its building's list has "FIGHT: <name>" (a list "fight" has only
  that: an arena): the boss's own program, a side-view fight with time bars
  in the style of 16-bit role-playing games, drawn from concept art
  (`battle_art.py` reads the subfolders of the concept folder and writes
  `server/bsxview/art/*.bin`; the concept pictures stay outside the project).
  `bsx_battle.bin` is 32 KiB LoROM: the code from `$80:8000`, the document
  at `$FF80` ("NPB3", the first fast channel LE 16, the number of parts),
  the header; two fragments (the code to at least `$4800`, the header). The
  program fetches its seven parts from consecutive fast channels when it
  starts (`fastStore.put`, named by their contents; about 1.3 s, and about
  1 s more to load the sound into the SPC700), each into a WRAM buffer, with
  "Loading n/7" (10 s without one: "No signal?"; no "NPB3": "NO GRAPHICS";
  Start leaves). The battlefield (BG2) shows once its part is in, so the rest
  loads on it, not on a black screen; the duel's lobby likewise. At its start
  the program clears its own RAM (`$0400-$16FF`; below it the BIOS's, kept
  for the town): the MiSTer keeps what the program before left there, and an
  old packet read as this fight's showed another boss before the armory. It
  acts on the fight (a rush's next boss, its battlefield) only after its
  first packet:
  - "NPS1": the battlefield, Heavenly Core (BG2 rows 0-17, its left half
    the right one mirrored, palettes 5-6), the windows' marble (rows 18-27,
    palette 7: blocks of the concept window's clean marble with soft edges,
    seamless across 128 pixels), 512 tiles at most; head: tiles, map, palettes
    and pulse offsets LE 16; the light's pulse: 8 steps of palettes 5-6 with
    the warm bright colours up to 30 % lighter, a step every 16 frames;
  - "NPH1": 384 sprite tiles (four heroes, Cael, Veyra, Brann, Astra, in the
    server's hero order, idle / step / attack / cast / hurt at 32 x 32, the
    pointing hand, a shadow, three light motes, a crystal, a chest, digits)
    and sprite palettes 0-6 (a hero each, the small sprites, the digits
    green and yellow);
  - "NPA1": the sound (below);
  - two "NPX1": six effects each (slash, fire, blizzard, thunder, heal, holy;
    explosion, shockwave, dark, spell charge, cast flash, status), each a
    frame count, a palette and 128 tiles (up to 8 frames of 32 x 32: the
    strips' labels dropped, the frames found by clear columns), kept in WRAM;
  - "NPF1": the boss, its idle and attack frames ("NPI2" each, 4 palettes,
    transparent, matched to each other on one canvas, 200 x 136 at most,
    511 tiles together), or one frame from an uploaded picture
    (`bossFrames`); the admin page's Events picks the look: Seraph Vorn,
    Abyssal Throne, or a picture of its own (`boss.json` `art`; none: the
    seraph); the boss's card changes it while its fight goes on (its HP,
    revision and fight kept). The warden's look (drawn by code, not from
    the concept art) is gone (the user 2026-11-28: "ta bort den där
    skitfula bossen"): a boss kept with it takes the seraph's; the Warden's
    mechanics stay a preset;
  - "NPE1": the armory's catalog (`armory.catalog`, copied to `$7E:5000`):
    a head of 16 ("NPE1", the number of items), then 32 bytes an item: name
    (10), tag (8), slot (0 weapon, 1 armour, 2 charm), price LE 16 (`$FFFF`:
    not sold, a boss's own), STR, MAG, DEF, MDEF, SPD, LCK, HP / 5, MP / 5
    (signed), the element of its blows.
  The screen (mode 1): BG2 the battlefield, BG1 the boss on the left (high
  priority under the top window's rows), floating up to 3 pixels, BG3 the
  windows' frames (the concept's: dark, lilac, white, lilac, a dark shade,
  rounded corners), the text (white with a dark shadow) and the gauges (blue
  frame, yellow, ends), the top window's marble by switching BG2's map rows
  0-2 (high priority); sprites: the heroes in their poses with shadows, the
  effect, the hand, the numbers, ten light motes rising slowly behind the
  boss. The NMI sends the sprites, BG3's rows 0-2 and 18-27, the pulse and
  the heroes' colours, and one job: the boss's frame (its map and colours)
  or half an effect (2 KB, its colours with the first); it sends only a
  finished frame (`dirty`), and the next frame's work starts only after
  that send, so a frame that takes longer than a frame (a packet's windows
  drawn while the MiSTer receives) leaves the screen as it was for a frame
  instead of showing the windows half drawn (they flickered on the MiSTer).
  A line longer than the top window (over 28 characters, such as "SERAPH
  VORN THE FALLEN gathers power!") scrolls: a banner as wide as the screen,
  HDMA channels 1-2 scroll BG3 on the line's row and mask it outside
  pixels 8-247 (window 1), the row's 32 map entries a ring the text moves
  through; a second's pause at the start, a pixel a frame, a pause at the
  end, from the start again.
  The fight's sound (`battle_sound.py`, `sound_driver.s`, `spc_asm.py`):
  the BS-X BIOS hands a downloaded program the SPC700 in its IPL ROM ($FE to
  port 0 until $BBAA), so the program loads its own sound. Part 2 "NPA1"
  (two blocks of offset, ARAM address, length, entry) comes into a 64 KB
  buffer at `$7F:0000` (before the effects' parts use it) and goes through
  the IPL: a stub that silences the DSP (echo writes off) and returns to the
  IPL, then the driver with its samples (synthesized, no recordings), which
  answers $5A $A5 in ports 2-3. An effect: port 1 its number, port 2 an
  argument, then port 0 a counter ($01-$7D); one a frame from a queue of 8.
  35 effects:
  - the menu: cursor, confirm, cancel, a buzz when refused, a chime when
    the bar fills;
  - the heroes: steps, slash, fire, ice, thunder, heal, potion, tonic,
    life, guard, revive;
  - the boss: its blow (Rend, or Crush by its name), Shockwave, Power up,
    Cataclysm after it (by the darkness), its roar when enraged;
  - a fall, explosions and the boss dissolving, a fanfare (two bars of our
    own in C), the chest and the crystals;
  - the mechanics: a status (a falling hex), a scope (a rising scan), a
    barrier (a bell arpeggio), its breaking (shatter), a stagger, a
    purchase (a coin).
  Each deed's sounds sit in a table of its frames (`cue`). The driver: 8
  voices, scripts at 200 ticks a second (notes, waits, pitch and volume
  slides, the noise generator, ADSR and GAIN, echo, loops), echo 64 ms with a
  low-pass FIR at `$D800`. Start sends $FE (the BIOS's own request) and the
  driver goes back to the IPL ROM, so the BIOS loads its own sound in the
  town. `sound_preview.py` plays the effects through a model of the driver
  and the S-DSP into WAV files (and their peaks: the DSP clamps the voices'
  sum before the main volume, so the voices are at 58 %).
  Everyone in the program fights the same boss on the boss event's HP. The
  server keeps the fight, driven by the time (no thread): a player is in it
  while Main fetches the live channel `$3F43` with the name (each sees four:
  themselves first, then those in the fight, then those in the armory).
  - **The armory** (`server/bsx_armory.go`), the first screen, already while
    the boss is coming (the top line "It comes Mon 15:04."; FIGHT! grey
    until it is here): HERO (Cael, Veyra, Brann, Astra: the looks), WEAPON,
    ARMOR, CHARM (a list each: owned, worn, a price in shards, a boss's own
    not found as "??????????" FIND; under it the picked one's tag and the
    stats it changes), FIGHT!, the player's shards. The catalog's 27 items
    by default: the free ones keep the fight as it was (Iron Sword, Leather,
    Trinket; Oak Staff, Tunic, Herb Charm trade one stat for another), 18
    cost 25-70 shards, Seraphwing, Deep Pearl and Ward Crest only their
    bosses drop. An item has stats (STR, MAG, DEF, MDEF, SPD, LCK, HP, MP),
    an element for blows, an 8-letter tag and at most one special: twin
    (blows twice at 60 %), heal (Cure and Life +30 %), sunder (blows leave
    the boss exposed 10 s: its DEF halved), taunt, life (back once a fight
    with a quarter of the HP), mana (MP back twice as fast), lucky (shards
    x1.5), scope (two a fight, two secrets each), ribbon (no poison,
    silence, slow), haste (no slow), firewall (fire halved), mirror (a
    quarter of the magic back at the boss), feather (the bar starts full),
    pearl (Tonic x2), crest (the first blow halved). Every player starts
    from the base (STR, MAG, DEF, MDEF, SPD 10, LCK 5, 2 Phoenix Downs, 3
    potions, 2 tonics, 1 scope; its HP and MP added to their level's, 0 at
    first, 150 and 40 from before levels read as 0); the bar takes 4 s x 20
    / (10 + SPD), slowed x1.5; MP comes back 2.5 % of their most (1 at
    least) every 2 s (every 1 s with mana). Gear changes only in the armory. Channels:
    `$2E80 + i` wear item i, `$2EC0 + i` buy and wear it, `$2F00 + h` the
    hero, `$2F20 + h x 4 + c` the hero in its colours c (0-3), `$2F08` into
    the fight. A victory gives each fighter 10 + 30 x
    their share (damage + half their healing) + 10 / 5 / 3 for the first
    three (lucky x1.5), and the boss's own item to one who has not got it,
    weighted by their share (the news line: "Bo found the Deep Pearl!"). An
    escape gives those who did something a third of the 10 + 30 x share (no
    bonus, no win, no item; lucky x1.5). The server looks at the fight once a
    minute, so a victory or an escape pays with nobody's program open.
    The admin page's Events has five tabs (`#events/<tab>`, kept after a
    form is sent; without JavaScript one under the other): The boss (its HP,
    phase, picture, hitters, who is in its fight, what was found, a test
    hit, remove), Boss settings (its mechanics: a preset or its own JSON;
    its fight: look, strength, pace, weakness, music), A new boss (the send
    form, HP 1000 at first), Players (each one's shards, wins, bought, found, gear; give or
    take shards; start one over), Player settings (the catalog and the base
    as JSON, checked by the server; As it came gives the defaults). The JSON
    editors check as you type, Format them, and show beside them what they
    say: the phases with their moves' shares, elements and parts, or the
    catalog as a table by slot. `bsx/armory.json`, `bsx/heroes.json`.
  - **One life** (the user 2026-11-28: "så inte den pågår i evighet, man
    borde bara ha ett liv, men man ska kunna kasta phoenix downs på sina
    medspelare"): one knocked out stays down (no coming back after a time
    any more); a friend brings them back with a Phoenix Down (command 10,
    `$2E50 + place`: on a friend knocked out only, a quarter of their HP,
    `phoenix` in the base, 2 each a fight; the program's Items list it as
    "Fenix", its count at packet byte 438) or Life; their own Life Charm
    once. The top line says so ("Knocked out: a Phoenix Down or Life revives
    you."; the packet's line holds 48 characters, both lines fit whole).
    When everyone in the fight is down the party has fallen ("The party has
    fallen. Fight it when it returns."): they stay out until
    the boss comes again; the boss keeps its HP and others in town may still
    go in. With one life the boss's blows are lighter for few (x0.75 alone,
    x0.9 for two), and after a brink (all to 1 HP) it waits 10 s and its
    turn ends (a sweep right after it took the whole party). A base saved
    before (`ko` seconds, no `phoenix`) gets 2.
  - **Own art** (the user 2026-11-28: "extrahera spritsen så man kan
    finjustera dom manuellt, eller tom kunna välja egna sprites för bossen
    i admin panelen", "och egen bakgrund, men måste så klart förhållas till
    snes upplösning och färger"; `bsx_bossart.go`): Boss settings, "Its art
    on the SNES", shows the fight as it starts (`GET /admin/boss/art?f=view`:
    the battlefield with the idle frame where `battle.s` puts it, x
    (21 - width) / 2 tiles, standing on row 18) and gives the boss's idle and
    attack frames (clear around) and the battlefield (256 x 144) as PNG
    (`f=idle|attack|scene`, `dl=1` a download). In again: `POST
    /admin/boss/sprites` (idle, attack optional) makes the "NPF1" (at most
    200 x 136, 4 palettes of 15, 511 tiles in both frames; the look its own,
    the fight going on too); `POST /admin/boss/scene` the "NPS1" (2 palettes
    of 15 for the battlefield, its tiles and the drawn marble's 512 at most,
    the light's pulse none; `bsx/boss.s.bin`, for every boss and the armory
    until `drawn`). A picture that fits the SNES (its canvas within the
    size, each 8 x 8 tile at most 15 colours, the tiles' colours shared out
    in the palettes, mirrored tiles once) is kept pixel for pixel; another
    is scaled (the boss: both frames alike, smaller a tenth at a time until
    the tiles fit; the battlefield: filled, cut at the sides or the top and
    bottom) and its colours made to fit with a soft dither (three quarters
    of the error, at most 40, not into a tile of another palette); too many
    battlefield tiles: the least different looks merged by their colours.
  - **Own bosses** (`bsx_ownboss.go`; the user 2026-11-28: "man borde
    kunna skapa helt nya bossar med egna namn i listan och olika mechanics,
    men baseras på de vi har så det inte blir helt åt helvete med stats";
    the scope "Lagom"): a library of at most 24 (`own_bosses.json`, its own
    frames `own_<key>.f.bin`), under Events: Own bosses. Each is a preset (its
    base: classic, seraph, abyssal, warden) with its own name (24), look (a
    drawn one, or its own idle and attack frames as for the boss), the
    element it is weak to and the one it is strong in, temper and names.
    Its mechanics are its base's: ATK, MAG, DEF, MDEF, phases, moves and
    weights as they are; the elements swapped as one permutation of fire,
    ice, bolt and holy so that its base's weakness (its first phase's) is its
    own and its base's strength (absorb, else immune, else resist) its own,
    in every phase's and part's affinities, every move's element, sear and
    counter alike (a base without one: weak or resist added); its temper
    calm (seconds between moves x1.15, power x0.9) or fierce (x0.87, x1.1);
    its phases' names (14) and lines (48) and its moves' names (12) its own,
    a charge's next move and a trigger's renamed with them; its riddle (48)
    its own or made from its elements. The result passes the admin JSON's
    checks. A new boss can be one of them (Or one of yours: its name when
    none is typed, its look and mechanics, Mech "custom"), and a rush's next
    bosses (`own:<key>`: its name, look and mechanics as they are then). Its
    HP follows its level as any boss's.
  - **The fight's windows** (the user 2026-11-28: "se till att menyn i
    bossfighten följer samma mönster så det blir konsekvent"): as the
    duel's. The boss on the left always (its name, phase, HP gauge, state,
    BRK and its gauge, its parts with theirs); on the right each place's
    block as mine in the duel (name and HP at columns 15 and 24, its bar
    and its MP below, or its state there: ARMORY, DOWN, GUARD, two
    statuses); with the menu my block, a row free, and the panels: Attack,
    Magic, Items, Guard, beside them the spells with their MP, the items
    (how many left below), or the friends to pick (the one under the hand
    on the field yellow, its HP below). A or Right opens, B or Left goes
    back, Magic and Items keep their last pick. The heroes stand on the
    floor as in the duel (the user 2026-11-29: "placera gubbarna bättre mot
    bakgrunden så de inte står i luften ... så som på pvpn"): their feet
    from 88 down to 136, a line down to the right 12 apart across and 16
    down.
  - **The bosses' arenas** (the user 2026-11-29: "2 nya arena bilder ...
    använda dom på bossarna"): the built-in default "each boss's own
    arena": Seraph Vorn's ruined temple in the clouds, the Abyssal Maw's
    sunken temple (`bsxview/arena_scene.py` from `art/arenas/`), by its
    look, else its mechanics, an own boss by its look or base; others, and
    the armory without a coming boss, the Heavenly Core ("core"). The
    parts as the cave's: two palettes of 15 by the tiles' colours, the
    tiles merged by clusters (medoids, their textures weighed) to 351;
    the seraph's sunlight breathes, the abyssal's water shimmers. A rush's
    next boss brings its arena (the user 2026-11-29: "fixa så den byter
    arena med"): the packet's 496-497 the battlefield's id (as the boss's
    look's, `bossArtID`) and 498-499 a fast channel with it alone; the
    document's 12-13 the id of the one it came with; the program, in its
    fight once the boss's look is there, fetches another into buffer 2
    (loading 4) and loads it with the screen off a moment (`pscene`: no
    stars from the one before, BG3's star rows cleared without them).
  - **The starfield** (the user 2026-11-28: "en alternativ bakgrund med
    rymden, parallax stjärnor och något festligt tecken som golv som lyser
    eller fadear ... behåll vår bakgrund och effekt, men gör alternativ"):
    a second built-in battlefield beside the drawn Heavenly Core, picked
    under Boss settings: Its art on the SNES (`/admin/boss/scenekind`,
    `boss.s.kind`; an own picture comes before either), for every boss and
    the armory (the arena has its own, the cave). Its part (`bsxview/space_scene.py` from
    the art in `bsxview/art/space/`, drawn by `space_art.py`;
    `art/scene_space.bin`) is an "NPS1" with its stars at the offset in
    head bytes 14-15 (0: none): their tiles (16 bits, at most 64), bands
    (16 bits, 1-24), the tiles (2 bpp), their map (15 x 32 words: BG3's rows
    3-17, from tile 256, priority 0: behind every layer, seen where the
    battlefield is clear), each band's lines and speed (16 bits; 8.8 pixels
    a frame, + to the left; the lines 120 in all). BG3's palettes 0-3 are
    the text's, so the stars use their colours. The program (`pstars`,
    `stars`) moves each band by its speed every frame and builds BG3's
    horizontal scroll as an HDMA table on channel 1 (lines 0-7 none, 8-15
    the scrolling top line's, 16-23 none, the bands, the windows none), two
    tables in turn so the one shown is never written; none while a page
    covers BG3 (the armory's, the duel's lobby). A page clears BG3's rows;
    leaving it puts the stars back. The floor's seal lights up through the
    pulse (8 steps of palettes 5-6). The marble under the windows is the
    drawn scene's. The admin's view draws the stars where they start.
  - **The arena's duel** (ROADMAP E6, research/pvp-duell.md; the user
    2026-11-28: "kör 1 mot 1 först, 1,5 s, visa mätaren, egen utrustning";
    `bsx_duel.go`): the building list `arena` gives DUEL (the fight's
    program in its duel mode: the document's byte 8 = 1) and the ranking.
    In the arena (its program asking within 6 s, or for 20 s from the
    first of the arena's parts its MiSTer fetched: the group's fast-store
    key starts with `duel:`, the request carries the name; so the others
    see a player while their program still loads, the user 2026-11-29:
    "det kan ta en stund innan man ser varandra i den lobbyn") a player challenges
    another ($2FA0 + their id), who accepts ($2F98) or declines ($2F99; it
    also takes one's own back; a challenge waits 30 s; two who challenge
    each other duel at once). A duel: a count of 3 s, then active time (the
    bar 4 s x 20 / (10 + SPD), filling all the time); the commands ($2F80 +
    n): Attack (lands in 0.5 s, "attacks"), Fire, Ice, Bolt, Cure (cast in
    1.5 s: the other sees only that one is cast, the server sends which to
    its caster only), Potion (a fifth of the HP), Tonic (half the MP),
    Guard (the next blow halved, +4 MP), Reflect (the next spell on its
    wearer back on its caster, 8 s), Protect (blows halved, 10 s), Shell
    (spells halved, 10 s); each for a full bar; MP in 64ths of the level's
    MP table (a spell 8, Reflect 6, Protect and Shell 5). Damage: the boss
    fight's formulas (gear, refining, the knacks) times a level's own scale,
    a usual blow (a Hybrid's) a sixth of the HP there and a usual spell (a
    Mage's) a fifth more (its longer cast, Reflect); Cure 0.9 of a spell; a
    duel's HP with the class's spread halved. Over at a KO, or after 5
    minutes the larger part of its HP left (else a draw); one whose program
    no longer asks loses. Elo (K 32, from 1000) by the armory's key; a win
    10 x shardScale shards, a day's first ten. The packet "NPD1" on
    $3F4C, 336 bytes: state (lobby, my challenge, challenged, the count,
    the duel, over), me and the other (HP, MP, the bar, flags casting,
    swing, guard, reflect, protect, shell, KO; the cast's part; its command
    to its caster only), 6 deeds, the lobby (6: flags, id, level, rating,
    power, name), the top line, each command's MP. The program (battle.s
    with `duel.s`, the same file; DOC + 8 its mode, LCHV its channel): the
    lobby a page of its own on the marble, shown from the battlefield's part
    on while the other parts come (BG2 on; not black, the user 2026-11-29:
    "innan man matchmakar i pvpn blir bakgrunden svart"), "Entering the
    arena..." until the first packet (the packet's copy cleared at the
    start: the hardware's RAM holds what it held), the boss's part not
    fetched (a duel has none; the gauges' colours set with the battlefield)
    (the server's line, the players
    with level, power and rating; yellow one who challenges me, grey one in
    a duel, red one I challenge; A challenges or accepts, B declines or
    takes it back, Start leaves); the duel on the arena's own battlefield
    (the user 2026-11-28: "den vill jag ha i pvp"; `arenaScene`: a cave with
    torches and a waterfall, `bsxview/arena_scene.py` from `art/arenas/cave.png`,
    itself from the picture, each pixel its cell's most common colour; two
    palettes of 15 by k-means, the cool one where blue rules, no dither; the
    least alike tiles merged until 351 are left; the pulse flickers the
    flames and shimmers the waterfall; the marble the drawn scene's; whatever
    the boss's battlefield is) without the
    boss: the other on the left turned to me, me on the right. The windows
    (the user 2026-11-28: "switcha paneler i under kategorier ... men det
    ska ändå gå snabbt", "aligna texten och barsen i en rak linje
    lodrätt", "lite margin top på menyn"): the other's (columns 0-11, all
    from column 1): its name, its HP gauge (red), its bar (gold) or, while
    it casts or swings, that one's progress (pale blue) with "casts" or
    "attacks", its shields on by name, one a row ("Guard", "Reflect",
    "Protect", "Shell"); mine (12-31, two lines: column 15 and 24): my name
    and HP, my bar and MP, a row free, then the panels: the categories
    Attack, Magic, Items, Defend at column 15 and beside them at 24 the
    commands of the one under the hand (grey while closed: Fire, Ice, Bolt,
    Cure; Potion, Tonic; Guard, Reflect, Protect, Shell), the open one's
    MP or how many are left on the row below. Up and Down move round, A or
    Right opens a category (Attack: A sends it), A sends, B or Left goes
    back; each category keeps its last pick; picking goes on while the bar
    fills and A sends once it is full (the hand bobs then); a shield of
    mine on is yellow. The gauges (`gauge_tiles.py`, BG3 tiles from GL2):
    a dark track 6 high, rounded, the fill 4 high with a light row (BG3
    palettes 1 and 3's colour 3), its left end on the column's first pixel
    under the text. A blow (the user 2026-11-28: "när man kör attack så
    borde gubben hoppa fram och attackera i en liten båge, inte med magi
    dock"): with its swing the hero leaps to the other in an arc (24
    frames, 14 pixels high), stays until its blow has played, leaps back;
    the slash's arc turned the blow's way. A deed:
    its doer's pose, the number on its target, its sound, its name (or
    "Reflected") in the top window; over: won, lost or a draw, its time,
    the rating and its change, the shards, "A: the lobby". Guard lasts
    until the next blow on its wearer or its wearer's next command (as in
    the boss fight). The duel's effects (the user 2026-11-28: "kör
    effekterna för reflect, protect och shell"; `bsx_duelfx.go`, drawn by `bsxview/duel_fx.py`): a duel's program
    gets its own fifth part ("NPX1", effects 6-11: Reflect a mirror pane
    with a shine sweeping across, Protect a bubble of joined six-sided
    plates growing from the feet, Shell a seal with four glyphs around an
    open middle, both breaking into arcs, Guard a shield brought up, the
    bounce a streak leaving the mirror towards the caster, the fight's cast
    flash); a broken one stops the server at its start. The program plays
    the deeds one at a time from a queue (11, in the fight's own deed
    buffer), each at least 20 frames after
    the last unless 4 or more wait; a spell sent back is one entry, its
    bounce on the one who sent it ("Reflected", a shimmer) and then the
    spell on its caster. A deed: its doer's pose, its effect on the target
    (blows, spells and heals the fight's: slash, fire, blizzard, thunder,
    heal; turned on me) and, once that effect is loaded and before the
    frame's numbers and sound are made, its number (an older one on that
    hero gone), hit, sound, name and the HP shown (a Tonic's MP leaves it).
    The HP, a KO (its HP shown 0), the results and their A follow what has
    played; the server's HP once nothing new waits. A spell sent back puts
    no cast pose on its caster when it lands on them. Deeds missed (the
    next new one not the one after the last played: more than a packet's
    6, a long gap) or a queue too full: what plays stops, nothing waits,
    that packet's deeds are not played, the server's state shows at once.
    One who leaves is one KO (the server's "Left"), not two. Bytes 331-332 are the duel's id (16 bits; the count of
    duels kept in `duel.json`, from a random one on a new server): a new
    one clears the queue and what showed, the HP shown its full HP, and
    plays that duel's deeds from 1 (more than the 6 a packet holds: the
    state at once, as for a gap); a program's first packet plays none of
    those before it (one that comes back mid-duel); the lobby clears the
    effects and stops loading them.
  - **Spells** (ROADMAP E7, research/spells.md; the user 2026-11-29: "i
    shoppen kan sätta spells på sin gubbe ... ett visst antal spells så det
    blir lite variation i fighterna ... lite taktik", "lägg gärna på fler
    spells"; `bsx_spells.go`): a player carries four spells, the same in
    the boss fight and the duel. Fire, Ice, Bolt, Cure and Life are
    everyone's (Fire, Ice, Cure, Life carried until one chooses); Holy 45,
    Drain 35, Poison 25, Slow 30, Silence 30, Regen 30, Haste 40 and Dispel
    35 shards. In the catalog ("NPE1", byte 4 all its items, 5 the gear's)
    the spells follow the gear: slot 3, bytes 21-24 the spell's id, its MP
    in the fight, its target (0 the foe, 1 a friend up, 2 one knocked out),
    its MP in a duel (64ths of the level's table; 0 none); the gear holds
    64 - 13 items at most. The armory's wear and buy channels take them by
    their place in the catalog: one owned goes on or off ("4 spells worn:
    take one off first"), one bought is put on when a place is free. The
    record keeps `spells` (their ids, in order) and `spell-<id>` in
    `owned`. **The boss fight:** the packet (504 bytes) has the four at
    500-503 (255 none); a spell is cast by its place (command 11 + k,
    `$2E58 + k * 8 + target`), Fire .. Life by their own commands only when
    worn. MP: Fire, Ice, Bolt, Poison, Slow, Silence, Regen, Dispel 8, Cure
    6, Drain 10, Haste 10, Holy 12, Life 14. Holy: the holy element, x1.25;
    Drain: no element (no affinity, sear or counter), x0.7, half of it to
    its caster; Poison: a bite of 0.12 of a spell after its MDEF every 2 s
    for 30 s (the caster's damage; it can fell it); Slow: its moves 1.3
    times as far apart for 15 s; Silence: no charge, barrier, status, heal,
    dispel or magic blow for 12 s; Dispel: its barrier gone, its
    regeneration stopped 20 s; Haste: a friend's bar two thirds as long for
    20 s (it ends a slow; a slow ends it); Regen: a friend 3 % of their HP
    every 3 s for 30 s. Deeds 23 Holy, 24 Drain, 25 a spell on the boss
    (flags: 1 poison, 4 slow, 2 silence), 26 Haste, 27 Regen, 28 Dispel;
    byte 487 the spells on the boss (1 poisoned, 2 slowed, 4 silenced); a
    friend's statuses 32 haste, 64 regen. **The duel:** the packet (344
    bytes) has each place's MP at 336-339 (255: not for a duel, or none)
    and its spell at 340-343; byte 29 of each duelist's block the spells
    on it (1 poison, 2 slow, 4 silence, 8 haste, 16 regen); a place is
    command 11 + k (`$2F8B-$2F8E`), the cast's command to its caster 32 +
    the spell's id for those after Fire .. Cure. All are cast in 1.5 s,
    hidden from the other. Holy x1.15 (12/64 MP), Drain x0.7 with half to
    its caster (sent back by Reflect: the other way), Poison 3 % of the HP
    every 2 s for 20 s (1 HP left at least; Cure does not end it), Slow the
    bar twice as long for 15 s, Silence no spells for 10 s (a Ribbon keeps
    the three off, a Haste Pin Slow: flag 16 no effect), Haste the bar half
    as long for 20 s, Regen 2 % every 2 s for 20 s, Dispel the other's
    Reflect, Protect, Shell, Haste and Regen (Reflect does not send it
    back); Life not for a duel. Deeds 13 Holy .. 20 Dispel. Balance:
    `TestSpellDuelPace` (four sets, each 40-60 % of the wins), the boss
    fight's `TestFightPace` with an informed four (two elements, Cure,
    Life). The admin's Players shows each one's spells.
  - **The heroes differ a little** (the user 2026-11-28: "de olika
    karaktärerna har ingen som helst olika attribut, det spelar ju inte
    roll vad man väljer", "det kan skilja lite på hjältarna iaf";
    `bsx_refine.go` heroTraits): on top of the class the gear makes, Cael
    HP x1.1, MP x0.9, MAG -2, DEF +2, MDEF -1, guarding a third lighter
    again; Veyra HP x0.95, MP x1.15, STR -2, MAG +2, MDEF +1, spells a
    tenth harder; Brann STR -1, MAG -2, MDEF -1, SPD +2, LCK +3, 5 % more
    critical blows; Astra MP x1.05, STR -2, MAG +2, MDEF +1, LCK -1, heals
    (Cure, Life, Potion) 15 % more (set with the duel's simulation too). About as much more as less (the stats
    -1 to +2 in all), so no hero is the best; a party of four is a little
    stronger, the boss's toughness 1 + 0.72 (n - 1) for it (was 0.65). Another
    hero taken in the armory changes the stats at once. The armory's page
    shows the hero's lean and knack (the hero list, the HERO slot).
  - **Refining** (the user 2026-11-28: "se till att items och sånt skalar
    ordentligt, man ska bli belönad att lvla upp och skaffa gear", for the
    arena's PvP later too; `bsx_refine.go`): every item a player owns can be
    refined +1 to +9 in the armory (channel $2F40 + item; refused in the
    fight, for an item not theirs, below the step's level, without the
    shards). Step n needs level 5 + 10 (n - 1) and costs the item's refine
    base (its price, at least 20, a boss's own 60, a multiple of 5) / 5
    times 5, 14, 26, 40, 56, 74, 92, 113, 135. An item on step n: its
    bonuses times (2 + n) / 2, its drawbacks as they are, a weapon's power
    + 2n. A weapon's power (`power` in the gear, 10 when none: the iron
    sword 10, the staff 6, Flamebrand and Frostlance 12, Storm Bow 11, Holy
    Rod 7, Twin Fangs 9, Great Axe 16) is in every blow: weapon power + L²
    x (weapon power + 2 STR) / 256 x 1.5. A victory's or an escape's shards
    times (boss level / 5)^0.9. Power: STR + MAG + DEF + MDEF + SPD + LCK
    + HP / 10 + MP / 5 + 2 x weapon power (the armory, the admin's Players;
    the arena's ranks later). The catalog: byte 30 a weapon's power, 31 the
    refine base / 5.
  - **The armory's page** (the user 2026-11-28: "Shoppen najs om den kunde
    va en egen sida så menyn täcker hela, lite som när man går in i
    settings i ett final fantasy spel"; battle.s `apage`): in the armory's
    menus the program shows a page of its own: BG2 the marble down the
    whole screen (a map of its own at $1C00, made from the scene's rows
    18-27, every other ten rows mirrored), no boss, the NMI sends all of
    BG3's rows (and once after it, cleared). Windows: the title and the
    shards; the hero (its sprite, name and colours, class, level, XP, HP,
    MP, ATK, STR, MAG, DEF, MDF, SPD, LCK, power); the slots; what is worn
    with its steps, or the slot's list (7 rows; +n, the price, OWN, WORN);
    the one picked: name, step, tag, its bonuses on its step, a weapon's
    power, price or OWN / WORN, the next step (Y: refine +n for C shards,
    +n needs level L, refined all it can be), the buttons. Y refines the
    item picked when the program finds the step allowed (the server checks
    again).
  - **The drawn art as files** (the user 2026-11-28: "extrahera gärna de
    som finns i bossfighten nu så jag kan finjustera och så lägger vi
    tillbaka"; `bsx_artfiles.go`): `ART_EXPORT=dir go test -run
    ZZArtFiles` writes `bsxview/art`'s pictures as PNG (the bosses' frames,
    `battlefield.png` 256 x 144, `marble.png` 128 x 80, each hero's five
    poses 160 x 32, the ui sprites, each effect's frames in a row);
    `ART_IMPORT=dir` writes the parts again from them (`ART_NOTES` what was
    not kept pixel for pixel, `ART_LOOKS` the heroes in the wardrobe's
    colours). A sprite's palette keeps the places of the colours still used
    (the wardrobe, the digits' colour 2), a new colour takes a free place,
    more than 15 the nearest; a picture of another size is refused; the
    battlefield gets the light's pulse again (battle_art.py's rule), the
    marble its own tiles (twice across).
  - **The wardrobe** (ROADMAP E5a, the user 2026-11-28: "kör resten"): the
    same program between fights. While the boss is not in town the lists
    Boss event and Boss fight only give "ARMORY: your hero" (the program
    named Armory) instead of FIGHT. Its packet is the armory's (phase 1):
    the player alone in place 0 with their hero, the top line their class
    and stats as far as 48 characters go ("Hybrid HP 120 MP 30 STR 12 ..."),
    after "It comes Thu 20:00." while the boss is coming. The boss shows
    only while it is coming (its HP in the packet); with no HP the program
    hides BG1. Heroes, colours and gear change at any time out of the fight
    and stay on the record (`look` in `heroes.json`). Those who were in a
    fight see its victory or escape for 10 minutes after it ended, then the
    wardrobe; its top line says "A: to the armory", and A there (channel
    $2F09, the user 2026-11-28: "när man går till bossen efter kommer man
    bara till victory skärmen hos bossen igen") takes them to the wardrobe
    at once, also when they open the program again. The results (the user
    2026-11-28: "när man klarat bossen behöver ju inte ens namn och hp
    visas längst ner, då är det bättre att göra plats till annat där, tex
    tid det tog, och a för shoppen"; battle.s `results`): one window under
    the battlefield instead of the boss's and the party's (no bars):
    Victory (or It escaped) and the time (m:ss), the damage and the rank (n
    of hitters), the shards and XP won, a level gained, the item found,
    "A: to the armory". Each hero has four colours: as drawn, and its costume (the
    hues heroCostume names; skin, hair and outlines stay) in three others
    (Cael blue, red, green, steel; Veyra violet, blue, green, red; Brann
    brown, green, blue, grey; Astra red, blue, violet, amber). The server
    adds the 16 palettes (hero x 4 + colours, 512 bytes) after the heroes
    part's own; the program keeps them at `$7E:6000` and gives each of the
    four places its own sprite palette, so two players with the same hero
    in other colours look different and only the one knocked out darkens.
    In the HERO list Left and Right change the colours of the hero under
    the hand ("Left Right: colours"); place 0 shows that hero in them while
    the list is open, A takes both. Hero byte in the packet (385, and a
    place's second byte): hero | colours << 2.
  - **The boss rush** (ROADMAP E5c, `server/bsx_rush.go`): a boss event of
    up to five bosses in a row, on its level and HP. A New boss's Then adds
    up to four after the first (the drawn ones: Seraph Vorn, Abyssal
    Throne, each with its own look and mechanics); the event keeps
    them (`rush`, the one now `stage`). When one falls the next is the boss
    at once (its name, look, mechanics, all its HP, nothing of it found);
    the news line says so ("Seraph Vorn fell to Alex! Next in the boss
    rush: Abyssal Throne (2 of 3)."). The fight keeps its players: each gets a
    quarter of their HP and MP back (one knocked out stands up with it),
    statuses gone, their bar full 4 s on; the next boss's first move comes
    12 s after the fall, the top line "Next: ABYSSAL THRONE! (2 of 3)". Each
    boss pays shards and XP as it falls; the victory window shows the
    rush's sum. The last one's fall is the rush's victory; coming back
    (Again, Comes back) starts from the first boss. A run starts with the
    first blow or the first one into the fight; its players are those who
    hit or went into the fight. Its score: 1000 a boss felled less 2 a
    second from its start to the last boss that fell (0 at least); an
    escape counts the bosses felled before it. Each player keeps their best
    run (`bsx/rush.json`, 200 runs); with member cards only members count,
    by their card. The list Boss rush (`rush`) gives a page with the rush
    now and the 20 best; the admin's Events has a Boss rush tab (the
    ranking, Clear) and the card says which boss of how many it is. The
    program: the packet's 436 the boss now (0 the first) and 437 how many
    (0 no rush); the document's byte 7 the boss the program came with, its
    parts 7 on each boss's "NPF1". When the boss now is not the one shown
    and no deed plays (after the fall's dissolve, which ends without the
    victory), the program fetches its part on buffer 2 instead of the live
    packets ("The next boss" in the left window), puts it in VRAM with the
    screen off a moment and goes back to the live packets (after 10 s
    without it, the boss as it was).
  - **Levels** (ROADMAP E5b, `server/bsx_levels.go`, the user 2026-11-27:
    "ja till nivåerna"): a player's level (1-99) and XP in their record
    (`level`, `xp` in `heroes.json`), a boss's level in its event (`level`;
    5 when none is set). After every fight (a victory or an escape) each one
    in it earns XP of the fight's worth for the boss's level b (20 + 8b +
    b²/2): 40 % for being in it, 40 % by what they did (damage plus half the
    healing, by the best one's), 20 % for a victory; times 1 + 5 % a level
    the boss is above them (twice at most), 1 - 10 % a level below (a tenth
    at least). A level l takes the worth of its own level times 1 + l/10
    (about one fight at first, two at 10, four at 30, ten at the top); 99 is
    the top. A level gained is on the news line ("Alex reached level 7!").
    The Member Office's boss fights show the level and the XP to the next,
    `{me}` "level 7", the boss's page "You are level 7; it is level 10.",
    the admin page's Players the level and XP (and Set the level of a
    name, 5-99, its XP from 0). New players start on level 5.
  - **The numbers by level** (`bsx_levels.go`, the user's material
    `research/bossfight-skalning-underlag.md`): a player fights on their
    level, or on the boss's "Everyone on level" (its `even`, with their own
    gear). HP and MP: the material's table (45/15 on 1, 120/30 on 5, 650/120
    on 20, 9999/999 on 99, straight between its points) times the class
    their gear makes them (taunt a Knight 1.40/0.50, heal a Healer
    0.90/1.50, more MAG than STR from the gear a Mage 0.80/1.40, else a
    Hybrid 1/1), the gear's and the base's on top, at most 9999 and 999.
    STR and MAG grow a point every 5 levels and another for the class's own
    (Knight and Hybrid STR, Healer and Mage MAG), SPD a point every 10. A
    blow: 10 + L² x (10 + min(2 STR, 255)) / 256 x 1.5; a spell: 4P + L x
    MAG x P / 32 with P = 3 + L / 2; Cure the same with P + 4; all at
    87.5-100 % (a critical twice). The boss's blows: 16 % of the HP of a
    player on its level (the material's usual blow, 15-25 %) times the
    move's and the phase's power and its ATK (or MAG) / 25, at 90-110 %,
    times (255 - min(240, 3 DEF)) / 256 of the one it hits (MDEF for
    magic); a charge's break grows as the suggested HP does. The admin
    page's boss has a level (1-99, 5 at first) and Everyone on level
    (empty: their own); its HP follows the level in the send form until
    one is typed (the card says it): 1000 x (level / 5)^1.75 to 50, at most
    100000 (1000 on 5, 11300 on 20, 23000 on 30, 56200 on 50: near the
    material's table). The packet's 389: the level the player fights on.
  - **A player's own follow their member card** (ROADMAP E5a): `heroes.json`
    keeps a member's record by their number (`#NP-...`, with the name they
    went by last), a guest's by name. At the start a name's record moves to
    the member who has the name (merged with one already there: shards, wins
    and secrets added, bought and found items joined). A member who changes
    their name keeps their hero, gear and shards; `Name~` is a guest of its
    own.
  - **The boss's mechanics** (`server/bsx_bossdef.go`,
    `research/bossfight-mekanik.md`), hidden from the players: the send form
    and the boss's card pick Classic (the fight as it was and the default:
    Rend, Crush, Shockwave, Power up then Cataclysm, faster below half, its
    weakness and strength from the form), Seraph Vorn, Abyssal Throne or the
    Warden, or the card takes its own JSON (`bossDef`): a hint (the
    armory's top line), ATK, MAG, its own item, 1-4 phases from shares of
    its HP, each with a name (14), a line when it begins, elements
    (physical, fire, ice, bolt, holy: weak x2, resist x0.5, immune, absorb
    heals it), seconds between moves, power %, DEF and MDEF % (0-90),
    regeneration (% a move; an element sears it for 10 s), a counter (an
    element, physical, magic or any: a blow back), two moves a turn,
    triggers (once in the event at a share of its HP: its next move), up to
    three parts and its moves by weight. Moves (names of 12): strike (one:
    the most threat three times in five, the marked one first), sweep
    (all), charge (a warning; damage of Break x (n + 1) / 4, n in the fight,
    before its next move staggers it, else it unleashes Then; 0 cannot be
    broken; a charge ends its turn), barrier (immune to blows or to magic
    until Hits of the other kind), status (poison: 4 % of the HP every 2 s
    for 30 s, never below 1; silence 15 s: no spells; slow 20 s; blind
    20 s: blows miss half the time; Cure ends poison and blind, Potion all
    four), mark (double damage unless guarding),
    execute (the one lowest in HP), heal (% of its HP), brink (everyone to
    1 HP), dispel (guards and Life Charms gone). A part (a name of 6, HP,
    left, right, top or bottom on its picture, its own elements) while up
    heals the core, shields it from blows, wards it from magic, or casts a
    move each turn; broken ("L.Coil falls"), it is gone until the next
    phase; its HP is per 1000 of the boss's (a boss of 500 HP has parts of
    half theirs). Ice then Bolt (or Bolt then Ice) within 3 s is a combo x1.5.
    Threat: damage, half the healing, decaying 10 % a boss turn. The last
    fifth of the event's time it rages. The secrets (weak, resist, immune,
    absorb per phase and element) are found by hitting it ("Bo: WEAK TO
    FIRE" for everyone) or with Scope; the event keeps them, the boss's
    building shows who found what, the admin can hide them again.
  - **The fight's length and pace** (the user 2026-11-27: "fighterna är
    lite korta och attacker är lite täta", "3-5 min"), by n, those in the
    fight (in it and seen in the last 6 s, knocked out too): its first move
    5 s after a quiet while; its seconds between moves times 1.6 for one,
    1.3 for two, 1.15 for three, 1 for four or more, times the admin's pace
    (calm 1.25, normal 1, hectic 0.8; in its fight's settings); two moves a
    turn only with three or more; a counter at most once in half its time
    between moves. A hit takes its amount / (1 + 0.72 (n - 1)) off the
    boss's HP and a part's (at least 1; the screens show the hit as it is,
    the shares go by it), so a party fights about as long as one alone; its
    regeneration, a healing part and its heals are 0.35 n / (1 + 0.72
    (n - 1)) of their numbers. A barrier needs Hits x (n + 1) / 5 hits (2
    for one alone of 5, 5 for four). On the HP for its level (below) each
    drawn boss lasts about 2 to 6 minutes for sensible players on its
    level, alone or as a party, on levels 5, 20 and 40, against one alone
    at most about 10 moves a minute (`TestFightPace`).
    Netplay hits are not shared out (1 HP a minute a player).
  - **Commands** as stream 2 tuned to `$2E00 + command * 8 + target` (Main's
    vote post; target 0-3 a place in the party the player saw last, 4-6 a
    part, 7 the core): Attack, Fire, Ice, Bolt (8 MP), Cure (6), Life (14),
    Potion (3 a fight, half the friend's most HP, 50 at least), Tonic (half
    their most MP, 15 at least), Guard (half
    damage until the next turn, +4 MP), Scope (`$2E4F`: one of its secrets
    for everyone). Callouts `$2F10 + f` (in the fight): "Heal me!",
    "Guard!", "Break it!", "Magic now!", "Blows now!", "Scope it!", "Nice!",
    "Thanks!" ("Bo: Heal me!" in everyone's top line for 4 s).
  - **The packet** "NPB4", 500 bytes: 4 phase (1 coming, 2 here, 3
    defeated, 4 escaped), 5 the player (0 armory, 1 ready, 2 waiting, 3
    knocked out), 6 the boss's bar, 7 flags (1 raging, 2 charging, 4 music,
    8 barrier against blows, 16 against magic, 32 exposed, 64 regenerating,
    128 staggered), 8 and 12 its HP and most (32 bits), 16 the newest deed,
    18-20 potions, tonics, scopes, 21-22 its phase and how many, 23 the
    charge broken so far (1-255, 0 unbreakable), 24 its name (16), 40 the
    phase's name (14), 54 the barrier's hits left, 56 four party records
    of 24 (there, hero | colours << 2, state 1-4 with 4 the armory, bar, HP, its most, MP,
    its most (16 bits), statuses (1 poison, 2 silence, 4 slow, 8 mark, 16
    blind), role, name (10) at 14), 152 six deeds of 20 (sequence, who (7
    the boss), kind (1-16 as before; 17 barrier, 18 break, 19 stagger, 20
    status, 21 scope, 22 the boss heals), targets (bits 0-3 places, 4-6
    parts, 7 the boss), flags (crit, weak, heal, resist, immune, absorb,
    combo, miss; miss on a sweep: the brink), amount, a name of 12), 272
    the top line (48), 320 two secrets known (28 each), 376 the player's
    damage (16 bits; 378 = 1: in thousands, "k"), 380 their rank, 381 of
    how many, 382 shards won, 384 the item found (+1), 385 the hero (| colours << 2), 386-388
    weapon, armour, charm (+1), 389 the level they fight on, 390 shards,
    392 a bit per item owned (8 bytes), 400 the parts (their number; three
    of 11: name (8), HP 0-255, role, place), 434 the XP won (16 bits, after
    the fight), 436 a rush's boss now, 437 of how many, 438 Phoenix Downs left; the armory: 440-471 each
    item's refining (4 bits, item 0 the low ones), 472 HP, 474 MP (16
    bits), 476-481 STR, MAG, DEF, MDEF, SPD, LCK, 482 power (16 bits), 484
    class (0 Hybrid, 1 Knight, 2 Healer, 3 Mage), 485 the weapon's power,
    486 the XP towards the next level in per cent; after a fight (won or
    escaped, for those in it) 488 its time from the first blow to the end
    in seconds (16 bits; a rush: its run's), 490 the levels it brought,
    491 the level now; 496 its battlefield's id and 498 a fast channel with
    it (the bosses' arenas, below); 492 the boss the fight shows now: its look's id
    (16 bits, never 0; 0 with no boss) and 494 a fast channel with that
    look alone ("NPF1"; 0: none). The program's document has the id of the
    look it came with at bytes 10-11. A program opened before its boss came
    (the armory's, with the drawn seraph) or for another boss fetches the
    look from that channel once its fight is on (phase 2; the armory's page
    stays), as a rush's next boss is fetched. The boss (BG1) shows only once
    a packet says it is there: not before the first packet, not in the
    wardrobe without a boss, not after it fell; a fight here again after a
    victory in the same run is a new one (the victory, its results and the
    music's fade undone). The user 2026-11-28: "Bossen blir osynlig för en
    spelare av nån anledning när första joinar", "i laddskärmen innan
    arenan visas bossen det vill man inte". The top line: the deed's name while it plays, else a
    callout or a secret just told, the charge ("... gathers power! Break
    it: 120"), the phase's line, or "Known: WEAK TO FIRE" in the fight;
    after a victory that brought a level "VICTORY! Level 6!". The armory
    shows the level over the shards, the victory window the XP under the
    shards.
  The program plays the deeds in order: the name in the top window, the
  hero steps forward (step) and strikes (attack) or casts (cast) while its
  effect loads into sprite VRAM, the boss shows its attack frame when it
  acts (and flashes), the effect's frames on the targets (Attack a slash,
  Fire, Ice, Bolt, Cure and Potion heal, Life and rising holy light, Tonic a
  charge, Guard a flash; the boss's blows explosions, sweeps shockwave
  rings, a charge's unleashing darkness, a new phase darkness; a fall the
  skull; a barrier rising shines, a break flashes and jolts, a stagger
  reels; a status its picture on each target; Scope the cast flash; the
  boss healing green), on a part where it stands (a quarter of the picture
  to its side), spells on the core in three places one after another;
  colour maths (Fire red pulses, Ice blue, Bolt a white screen), numbers
  that bounce (white damage, yellow critical or weak, green healing), a hit
  hero blinking light and kneeling, back; a weak hero (under a quarter of
  their most HP, its number red in the party window) kneels,
  a fallen one kneels darker; the brink a red flash and everyone's HP to 1.
  With deeds waiting it plays at twice the speed. While a barrier stands the
  boss is tinted (gold against blows, blue against magic); charging it
  glows red. The left window: the boss's name, its phase's name (with two
  phases or more), its bar, its state (STAGGERED, BLOCKS MAG, BLOCKS HIT,
  POWERING with the break gauge BRK, RAGING, REGEN, EXPOSED), its parts
  with their bars (grey when broken). The right window: the party, with
  ARMORY, DOWN, GUARD or two statuses (MRK, PSN, SIL, BLD, SLW). A full bar
  opens the menu (Attack, Magic (grey when silenced), Items, Guard; Magic's
  MP costs, greyed when short; Items: Potion, Tonic, Scope with how many)
  with the pointing hand, B back; Cure, Life and Potion pick a friend with
  the hand; Attack and Fire, Ice, Bolt with parts up put the hand on the
  boss: the core and the parts by the D-pad (the name in yellow), A
  strikes, B back. Holding L or R (in the fight, also while waiting) shows
  four callouts in the right window; a direction sends one (one a second).
  The fall: explosions, flashes, the boss dissolves into light (mosaic), a
  chest falls where it stood with crystals sparkling, the heroes jump with
  their arms up: "VICTORY!", the player's damage, rank, shards and the item
  found. Battle music: an MP3 plays through the MSU-1 as track `$F0FF`
  (the radio's station 255 loops it), fading out at the end; the town's
  music is off meanwhile (Main, as for the radio). Which song
  (`boss.fightMusic`): the boss's own when it is one of the library with
  music of its own (its card, `own_<key>.mp3`; the event remembers it as
  `own`, so does each stage of a rush), else the one sent with the event
  (`boss_music.mp3`), else a rush's first boss's own. The packet (506
  bytes) has P_FLAGS 4 and at 504 the song's mark (the event's 1, one of the
  library's 2 + its number, none 0): when the mark changes while it plays
  (a rush's next boss with a song of its own) the program asks for track
  `$F0FF` again, and Main streams the song now from its start. The arena's
  duels have their own (`arena_music.mp3`, Events: The arena): the duel's
  packet's byte 333 is 1, and from the count to the results the program
  plays track `$F0FE` (station 254); back in the lobby it stops. Start leaves
  (B too outside the fight, except in the armory's lists). In Mesen it is
  tried as a ROM: `tools/bsx_mesen/prog.lua` writes the server's packets
  into the buffer (`PKTS`, `BUFCH`, `QUIET`) and a fast channel's part into
  its buffer when the program tunes it (`PARTS`: `part_XXXX.bin` and
  packets `q0.bin...` from `FIGHT_OUT=dir go test -run ZZFight2`;
  `FIGHT_MECH` seraph (its three phases, a charge broken, a barrier,
  silence, a scope, a knock-out, the victory) or abyssal (its coils aimed
  at and broken, blind, the pearl found), `qc.bin` the armory before it
  comes); through the BIOS Mesen's 1000 frames a second hit the
  sound-handshake race with files this big.
- **The game of the week and the news line** (`server/scores_week.go`,
  `server/bsx_ticker.go`, ROADMAP 6G G5): the admin picks a game with a score
  description and 1-14 days (optionally again when it ends); each player's
  best score in that time ranks the week (also below their all-time best).
  `{week}`: "Game of the week: Kung Fu, until Mon 18:00. Leader: Bo 52000."
  (no scores: "... No scores yet: be the first!"; ended within 3 days: "Bo
  won the Kung Fu week with 52000!"; else "No game of the week."). A
  building's High scores list starts with "WEEK: <game>" (its ranking). The
  news line `{ticker}`: the newest three of the last day (20 kept,
  `bsx/ticker.json`) of: a new record ("Alex set a new Kung Fu record:
  90000!"), the week won, a live quiz won ("Cy won the live quiz Music with
  900 points!", once when it ends), a challenge made ("Bo challenges all to
  F-Zero at 20:00."); none: "Nothing new in town today." The admin page
  starts and ends the week, lists the earlier weeks and clears the news line.
- **The challenge board** (`server/bsx_board.go`, ROADMAP 6G G4): a building's
  list "board" downloads the viewer in mode 6 (document mode 5): the open
  challenges ("Alex: Kung Fu 20:00, 2 in", soonest first, six shown) and the
  four newest quick messages. A: "I'm in" on the one picked; X: a new
  challenge (a server game, Up/Down, and a time, Left/Right: now, in 15/30
  min, in 1 hour, at 20:00/21:00/22:00); Y: one of four fixed phrases on A, B,
  X, Y ("Anyone up for a game?", "GG, well played!", "Who is on tonight?",
  "Join my room!"); never free text. Sent as answers are (Main's vote post
  with the player's name): `$2800 + game*8 + time` a new challenge (the
  document's games: NES then SNES, sorted, at most 64), `$2C00 + n` "I'm in"
  on challenge number n, `$2D00 + n` phrase n. Poll slots are `$2000-$27FF`
  (128). A challenge goes 30 minutes after its time, a message after a day
  (20 kept); one challenge per player and game, 12 at most; kept in
  `bsx/board.json`. `{challenges}` (three) and `{messages}` (three) in texts.
  The admin page lists both and removes a challenge or clears the messages.
  **Live** (the user 2026-11-29: "det vore najs om challanges laddade om
  automatiskt när nån skrev"): the document names the live channel `$3F4D`
  (bytes 14-15) and its text keeps six places for challenges and ten for
  messages (the newest first). While the board is open the viewer reads that
  channel (Main fetches it every 250 ms while it is read): "NPBL", a mark of
  what follows (16 bits, another when anything changed), the counts, six
  places (the challenge's number, its 28 characters) and ten message lines.
  A new mark goes into the board's own copy of its document and text in
  WRAM (`BDOC` `$0400`, `BTEXT` `$0420`, copied at its start: the program in
  PSRAM is not written) and the list is drawn again, the one picked kept in
  range. After an answer stream 2 goes back to the live channel 3 frames
  later, as in the live quiz. A server without the channel: the board as
  downloaded, as before.
- **The directory's texts have limits of the BIOS's own** (the format and SatellaWave allow 254 bytes for both). Past one, the BIOS halts after a download from that building, even of another file: a BRA to itself at `$81:C1CE`, and the program never starts. Tried in Mesen 2026-11-25:
  - **A file's description: 150 bytes** (`bsxDescMax`), whatever the letters: 150 "x", "W" or words go, 151 halt. The viewer's Radio (127) halted beside a description of 181.
  - **A building's message: about 510 pixels**, line breaks or not: 63 "m" go and 64 halt (8 pixels each), 70 "W" go and 75 halt (7), 85 "x" go and 86 halt (6), 87 bytes of ordinary words go and 88 halt; eight short lines (55 bytes) go. The directory cuts it at 60 bytes (`bsxFolderMessageMax`), which fit with the widest letter.
  - The welcome message (its own channel) is not one of them: 99 "m" go.
  - Both are cut at a space or a line break in their last 20 bytes, when there is one (`bsxClip`).
- **Games and rooms of other cores from the town** (ROADMAP 6G G2): the
  server's NES and SNES games (with their md5) are in the matchmaker's index as
  `LCI game <core> <md5> <name>` (spaces as `_`); NES rooms as rooms. Picking
  one: an SNES game loads from this core's lobby (`netplay_server_game`); a
  NES game or room makes Main write `/tmp/np_bsx_go` ("game <md5>" or "room
  <id>") and load the newest `NES_netplay_*.rbf` (in `_Netplay/_Cores`, else
  `_Netplay`); the Main that runs
  with it (`bsx_go_poll` in `netplay_poll`) loads the game from "Server games"
  or the room's file (joining) once its lobby has it, as if picked in the OSD
  (index 1), and gives up after 30 s. A server game started so is hosted
  (Main sets the core's Netplay option to Host first); a room joins. A game
  someone waits with already shows as "Kung Fu - Alex hosts" and joins that
  room instead. Game Boy and other cores' rooms keep
  the message. Since the menu's Host and Join, the go state is in memory for
  a pick made in the same Main (the menu's MGL), and the game loads with its
  save, as from the OSD.
- **Polls and quizzes** (`server/bsx_polls.go`, ROADMAP 6K I6): written on the
  admin page (section Polls): a poll (one question, 2-4 answers) or a quiz (up
  to 15 questions, 2-4 answers, one marked right with `*`), as text: the
  question's line, then one answer a line (at most 26 characters), an empty
  line between questions. At most 100, each a slot 0-255; in `bsx/polls.json`.
  A building's list `polls` shows them, newest first. The viewer shows the
  question in red and the answers by round badges of the controller's
  buttons A, B, X, Y in their colours (BG3 palettes 4-7: no picture on these
  screens); pressing one answers. A poll's answer goes back as stream 2 tuned
  to `$2000 + slot * 16 + answer`, a quiz's score at its end as `$2000 + slot *
  16 + score`; then a poll shows each answer's share as a bar in its colour
  (from the broadcast) and "Thank you", a quiz after each question "RIGHT!" on
  green or the right answer on red, at the end the score and the best five.
  Main sends each tune in `$2000-$2FFF` (each generation once) to `POST
  /bsx/vote?key=<key>&ch=<channel>&name=<the player's name>` on BsxNet's
  thread (at most 8 waiting); the server takes one a second from an address,
  keeps a poll's latest answer per voter (name and address) and a quiz's best
  score, and the results go out with the next broadcast. Changed questions
  start the votes again; the admin page shows the bars and the best.
- **The live quiz** (`server/bsx_live.go`, ROADMAP 6K I6, like Satella-Q): the
  admin page starts a quiz live (now or in up to a day; 5-60 seconds a
  question), shows its state every 2 seconds and stops it; the run is kept in
  `bsx/live.json`. The town's polls list starts with "LIVE: <title>" (until
  30 minutes after its end). The viewer (document mode 4: the live channel,
  the first answer channel) reads the state on the live channel `$3F40`,
  which Main fetches from `/bsx/ch?...&name=<the player>` every 250 ms while
  the feed reads it ($3F40-$3F4F, no cache; stops 3 s after the last read):
  `"NPLQ"`, the state (0 waiting, 1 asking, 2 the answer, 3 the end, 4 none),
  the question, the questions, seconds left and the state's length (waiting:
  seconds and minutes), the right answer, the answers, the players, the
  player's points, place, answer and its points, a counter, and 15 lines
  (the question, the answers, the best eight). Waiting: "GET READY!", the
  time to the start, the players; asking: a yellow timer bar, the question,
  the badges; A, B, X or Y answers once (stream 2 to the answer channel, back
  to the live channel 3 frames later), then "ANSWER LOCKED"; the answer: the
  right one on a green band, "RIGHT! +points", "WRONG!" or "NO ANSWER", the
  ranking, the player's place and points; the end: "FINAL RESULTS". A right
  answer gives 500 + 500 x the time left / the question's time; the first
  answer counts. Players count while their Main fetches the state (6 s) or
  once they have answered. `-export-bsx` writes the state of that moment as
  `BSX3F40-0.bin` (an emulator sees it still).
- **Drafts:** an article, a poll or a quiz can be saved as a draft or taken
  out of the town ("Unpublish") and kept; published again it is the newest.
  Drafts are in no list, magazine or daily paper; a draft quiz can still go
  live.
- **Magazines** (`server/bsx_magazine.go`, ROADMAP 6K I4): a building's list
  `magazine:Category` is one line, the category's articles as pages (as
  articles: a slideshow's pictures as its slides); `daily` is the day's paper,
  made anew with each broadcast: a page "On the server today" (the rooms, the
  records, the high scores), the articles of the last 7 days (at most 10) and
  the news of the last 24 hours (at most 20, with their thumbnails). The line's
  description lists the pages; one page alone is that document.
- **Articles** (`server/bsx_articles.go`, ROADMAP 6K I1-I3): written on the
  admin page (tab Articles): a title (at most 80 characters), a text (6000), a
  category (30, no `{ } :`), up to 30 pictures (JPEG or PNG, at most 8 MB
  each, converted at once to both sizes; only the converted blocks are kept)
  with captions (56 characters), shown as an article or a slideshow, seconds a
  picture (0-60) and the transition. Pictures can be added, captioned, moved
  and removed. At most 200, in `bsx/articles/articles.json` and per picture
  `<id>.a.bin` and `<id>.s.bin`; an older article's single picture (`<id>.bin`,
  one palette) is taken over on loading. A building's list `articles` (all) or
  `articles:Category` shows them newest first: the title in the list, the start
  of the text as the description, the viewer when downloaded. The admin page
  shows the pictures as the SNES does (`/admin/articles/picture?id=&size=a|s`,
  logged in only) and the text as the viewer wraps it.
- **An article's own colours** (ROADMAP 5c, `server/bsx_colours.go`): "Own
  colours" in the article's form gives the background, the text, the header
  (the band at the top and the headings) and the footer (`#rrggbb`, kept
  rounded to the SNES's 15 bits: a channel `(v*31+127)/255`, shown as
  `v<<3|v>>2`; in `articles.json` as `colours`). The viewer gets the text's
  16 colours in its document (above) in place of its own: the letters on a
  band are the background or the text when either stands out from it
  (4.5:1), else white or black; the grey line (the category and the day) is
  the text a third (then a sixth) of the way to the background while it
  stands out, else the text. The slides keep their dark. The form's preview
  works the colours out the same way and warns under the fields when the
  text, the headings or a band's letters are below 4.5:1 (WCAG AA). Without
  the tick the viewer's own colours. Seen in Mesen 2026-11-26.
- **Member Office** (list `member`, offered with member cards on; ROADMAP 6M
  P2): each player's own card, built into their broadcast (`/bsx` with their
  name and ticket: the broadcast and its version are theirs; Main keeps each
  one's own, nothing new in Main or the BIOS). The items: "Your member card"
  (name, member number, since when, blocked), "Your matches" (matches, time,
  the game played most, the player played most with: the history by card),
  "Your high scores" (their places, best first) and "Your boss fights"
  (fights won, shards, secrets found, bosses' items): each a summary in the
  line and a page in the text viewer when downloaded (the card's page has
  everything, and the latest ten matches with whom). A guest's list says how
  to have a card; the export (`-export-bsx`) is nobody's.
- **Every line of a list has something behind it:** a file (the text viewer:
  a line with nothing else gets its name and text as a page) or a room to
  start. A line whose file is empty is the BIOS's Error 22 when downloaded
  (seen in the Member Office, 2026-11-23). `{me}` in any text: the
  player's card in a line ("Bo (NP-ABCD-EFGH): 12 matches, 120 shards"; a
  guest "Bo (no member card): 40 shards"; nobody: "Visit the Member Office
  for your card."). The boss's page (list `boss`) begins with the player's
  own shards when they have some ("You have 120 shards: spend them in the
  armory before its fight (FIGHT).").
- **Receiver test** (list `rxtest`, `server/bsx_rxtest.go`, `bsxview/rxtest.s`,
  ROADMAP 6K I0): a program that reads the receiver's stream 2 for 10 seconds
  on each of two channels the server sends test packets on (`$01F0` at Main's
  pace, `$3F01` in Main's fast range), checks every byte (each packet 187
  frames: the header and 4104 bytes `j & 0xFF`) and shows frames, bytes a
  second, packets and bad bytes.
- **Thumbnails:** an item's picture from the feed (Atom `media:group/media:thumbnail`
  as YouTube has, RSS `media:thumbnail` or an `image/` enclosure; http(s) only)
  is fetched with the feeds' fetch (public addresses only, 1 MB, 10 s) after a
  refresh, converted once (a picture at most 224x128, as above; one fetched
  before that, 128x72 with one palette, is read as a picture too) and kept in
  `bsx/thumbs/<item>.bin`;
  it goes when its item goes. A thumbnail that fails is tried at the next
  refresh; without one the viewer shows only the text.
- **Publish and undo:** a publish writes `town.json` atomically and keeps the
  one before in `bsx/history` (the last 10); undo puts the newest back.
- **The schedule** (`server/bsx_schedule.go`, `schedule_page.go`): the town's
  week in the broadcast's zone, one model for three places. In it: the
  programs' (not those off the list) and the radio stations' hours, the TV
  channels' slots, the boss's comings (when it comes and until when, a daily
  or weekly boss each time in the week; a rush with its bosses' names; here
  now with its HP), a live quiz's start (asking now: its question), the
  players' challenges (their game and who is in; one whose time passed stays
  on now for 30 minutes as on the board) and the game of the week (until its
  end, with the leader). Each row has a time ("20:00-22:00", a moment
  "19:00", on now "until 22:00" or "until Sun 20:00", "always"), a kind
  (Program, Radio, TV, Boss, Boss rush, Live quiz, Challenge, Game of the
  week) and what. On now first (with what is always on), then the week from
  today, a day with something on it as "Today, Thursday 26 Nov", "Tomorrow,
  ...", "Saturday 28 Nov", its rows in start order; "An end before the start
  runs past midnight." when one does.
  - **In the town:** the viewer's page "Schedule" (the zone in its head): On
    now and each day a red heading, a row its time and kind on a line and
    what under them two columns in (a text line `\x01` a heading, `\x02`
    time, tab, kind, tab, what; `bsx_view.go`), so a name never breaks beside
    the time. The list `schedule` (admin: "Schedule", offered whenever the
    town is on) is that page as one line, for a building of its own; the list
    `programs` has it first; a TV channel's list has the channel's own week.
  - **A web page:** `/schedule`, the same week (a table a day: time, kind,
    what; on a phone a row is the time and kind over what), the zone and the
    time now in its head, reloading every 5 minutes, linked from the status
    page's line ("Schedule"). `bsx_schedule_page=on` (the default) lets anyone
    with the server's address open it; `off` answers 404 and drops the link.
    The admin page's Schedule shows the week and switches it at once (and
    writes the line in the ini). Only with Satellaview on.
- **The broadcast's clock** (`server/bsx_clock.go`, Main `support/snes/bsx_net.cpp`,
  `bsx.cpp`; ROADMAP 5d P3, `research/msu-stromning-och-klockan.md`): one
  time zone for the whole broadcast, the owner's: `bsx_tz=` (an IANA name such
  as `Europe/Stockholm`; empty or none: the server's own), set on the admin
  page (Town, "The broadcast's time zone": checked, written to the ini, in
  effect at once; the zones are in the program, `time/tzdata`). The radio's
  and the programs' hours are in it. `GET /bsx/clock?key=` answers `NPCK1`,
  the server's time (unix ms), the zone's offset from UTC now (s) and its
  name, tab-separated. Main asks it when the BS-X broadcast starts and every
  10 minutes (again at each poll until it has it), takes the skew from half
  the request's time, and while a BS-X game runs with the server gives the
  core's RTC that time in that zone (`user_io.cpp` `send_rtc`, one hook:
  `snes_bsx_rtc`), at once when it is first known or moves (more than 1 s or
  another offset), else at the RTC's usual minute; the core's time channel
  (channel 0, `BSX_BS.vhd`) reads the RTC as before, so every MiSTer has the
  server's time. Without the server (or `bsx=sd`) the MiSTer's own local time,
  as before.
- **The pages' look** (`server/ui_style.go`, shared by the status page
  `server/web.go` and the admin page "Broadcast Studio" `server/admin_page.go`):
  the Super Nintendo's, drawn plainly. Dark greys by default (the admin
  page's from before: page `#313338`, panels `#2b2d31`), or the console's
  light greys with the header's button (*Light mode* / *Dark mode*; kept in
  the browser, `localStorage` `np-theme`, set in the page's head before it is
  drawn; without JavaScript dark), the controller's four colours on what can
  be pressed (A red: save and go, B yellow: undo, X blue: add, Y green:
  approve) and as a four-colour band along the top; flat panels with a
  one-pixel line (no shadows, gradients, glow or animation); labels above the
  fields, every field and the button beside it 36 px high, ticks in line with
  their words; text at least 4.5:1 on its background in both (large headings
  3:1; red, blue, green and yellow words lighter on the dark). Headings in the
  server's own font, "Netplay Display" (`server/np_display.ttf`, drawn by
  `server/fonts/display.py`, GPL-3.0 as the server): condensed, heavy,
  slanted, with rounded corners (its R a B without its bottom: P as it is, and
  under its bowl's round lower corner a straight leg, its top rounded where
  they meet; no diagonal leg). The owner's logo and heading font replace
  them: **Look** on the admin page, or by hand in `<data_dir>/look/`
  (`logo.png`, `.jpg`, `.gif` or `.webp`, at most 512 KB; `heading.ttf`,
  `.otf`, `.woff` or `.woff2`, at most 2 MB; the kind from the file's first
  bytes, never its name: a picture given as the font is refused, and the
  other way). Both pages take them from `GET /look/logo` and `/look/heading`
  (no key: the pages show them; 404 without a logo; the server's own font
  without one of the owner's), addressed with `?v=` (the owner's file: its
  time and size; the server's own font: a CRC of it) and cached for a year.
  Without the owner's logo both pages show MiSTer-Kun, the MiSTer FPGA cat by
  HeWhoIsRed (free to use: MkDocs_MiSTer's LICENSE; `server/assets/README.md`),
  as three masks in the theme's colours (black lines, the fur the ink, its
  pink the heading's red), and the tab's icon is the cat on a dark square. The status page: the libraries on the left,
  and two tabs, Rooms and Games (radio inputs, no script needed; kept in the
  browser, `np-view`; picking a library shows Games); a long list a page at a
  time with its pages under its table (from 25 rows; 25, 50, 100, 200 or all
  a page, `np-per`). On a wide window the page fits it: the header, the tabs,
  the pages and the footer stay in view and the table scrolls (its head row
  stays at its top); on a narrow one the page scrolls and the footer stays at
  the window's bottom. The admin page: a
  menu of sections (one at a time with JavaScript, all of them without), an
  overview (the figures as two lists, the welcome message on air), the town as
  building cards with a sticky Publish bar, the radio's stations and its
  library on two tabs (`#radio/stations`, `#radio/library`), article and poll editors with a
  live picture of the MiSTer's screen drawn as viewer.s does (scroll and Y
  under it); the BS-X windows only where the MiSTer shows them. The status
  page: the libraries as a menu (radio buttons and CSS, no script needed), the
  rooms as a table (core, game, host, player 2, state), each library a table.
- **The admin page `/admin`** answers only to loopback and private addresses
  (10/8, 172.16/12, 192.168/16, fc00::/7, from the connection, no header is
  trusted); from anywhere else 404, the same answer as a page that is not
  there (nothing shows there is an admin page; the log says it), also with
  the password or a session.
  `admin=off` turns it off (404). There is no setting that opens it to the
  internet: from outside only netplay, `/bsx`, the games and the status page.
- **Login:** `admin_key` (made on first start and written to the ini; the log
  says where, never the key itself; not the players' `key`). A session is a
  random cookie (HttpOnly, SameSite=Strict, path `/admin`, 12 h). After 5 wrong
  passwords from an address: 1 minute's wait, doubling (at most 64 min).
- **Changes** are POSTs only, each with the session's CSRF token and, when the
  browser sends one, an `Origin` of this server. At most 64 MB per request.
  Every login, wrong password, publish, undo, import and game change goes to
  `bsx/audit.log` with the time and address.
- **What the page does:** the town (preview of what is sent now, a counter and
  the characters that cannot be shown, buildings added and removed, people,
  season, month; Publish, Undo); a SatellaWave import (all files of the export
  or a zip; `BSXhhhh-N.bin` in any letter case, other files skipped, a channel
  map needed, 64 KiB per file, 4 MiB in all; replaces `bsx/SatData`; "send it
  right away" switches the source); the games the server hands out per core
  (NES `.nes`, SNES `.sfc .smc .bs`, Game Boy 2P `.gb .gbc`; at most 16 MB; the
  file's own name only, no folders or characters a Windows or FAT drive
  refuses; an existing file is not replaced; delete only files listed in that
  core's folder).

### 16.6 Tests (Satellaview)

| Test | What | Pass |
| --- | --- | --- |
| T3x | `test_bsx_feed` (in `make -C Main_MiSTer/support/netplay/test`): `bsx_feed.cpp` against a model of 16.1 and a reader like the BIOS (at most 20 frames per 60 Hz frame, all statuses then all data, and frame by frame): one file repeating, three files in order with wrap (one larger than the queue, one with a partial last frame), a reader of 3 frames per 60 Hz frame, a channel change mid-packet, a batch for an old generation, a channel without files (retry, then a file appears), channel 0, two streams, a core reset | every packet the reader completes is a whole file in order, no frame without its start/end flag, no packet start before the previous one was read and 20 ms passed, nothing for channel 0 or an old generation |
| T2x | `snes_sim bsx_bios.rom --bspak <.bs> [--satdata DIR]` (`make -C SNES_MiSTer/sim`; the BS-X mapper and the queues in Verilator, the feed is `bsx_feed.cpp` driven like Main), `sim/bsx_satdata.py` makes DIR from the core's built-in broadcast, optionally with another welcome text; `python3 -I sim/bsx_t2.py`: a test program in the BIOS's place reads the queue frame by frame and in the BIOS's order (count, statuses, data), with one file repeating, three files with wrap (one larger than the queue, one with a partial last frame) and a channel change mid-packet | `bsx_t2.py`: every packet the program completes is a whole file in order with its flags, only the new channel after a change; the BIOS: without `--satdata` it runs as before, with it the town shows the welcome text from DIR |
| T4x | Quartus build of SNES with the queues | timing met |
| T5x | the MiSTer: a `.bs` game with `games/SNES/SatData` | the town shows the SatData broadcast; without SatData the built-in one (passed 2026-11-21: the SatData welcome text on screen) |
| Server (Go) | `bsx_test.go` (`server/build.sh`): text, message, town status, directory, channel map and packets against SatellaWave's export as worked out by hand; `/bsx` with a wrong key, 304, another welcome text, `bsx=off`, a SatData folder (names, order, a file too large), `-export-bsx` | all pass |
| Server (Go) | `bsx_hold_test.go`: the two ids (a person or the music alone changes only the town status's id; a text both; the same town the same ids; another directory id always with another town status id); the hold (a text a player's town has waits 15 minutes, another player gets it at once; rooms, the server's games, `town.json`, the admin page and a new day at once; the people in town never held; `bsx_hold=0`; at most 256 players); `TestTownHoldOnAir`: a program on at 22:00 listed for 22:00 at 21:59 and on the air at 22:01 at once (fails without), nothing new at 22:03, a station on the air at 22:05 in `{radio}` at 22:06 at once | all pass |
| Mesen (BIOS) | the made town in `tools/bsx_mesen/run.sh` with the files swapped in the town (a Lua script copying them at a frame): a new town status id alone, a new directory id alone, the message alone, both ids | only both ids make the BIOS reload (St.GIGA's "The program is about to begin", the player back at Home, the directory read again); the town status id alone is taken quietly; the directory id or the message alone is not read again (2026-11-24) |
| T3x net | `test_bsx_net` (`make -C Main_MiSTer/support/netplay/test`; `BSX_SERVER=` a server with `/bsx`, else the server part is skipped and says so): `bsx_parse` with a good body and seven broken ones; against the real server: the files Main holds equal `-export-bsx`, 304 keeps the version, a wrong key gets nothing, no server gets nothing, stopping is quick | all pass; a fetch that drops a file fails |
| T2x server | the server's made town (`-export-bsx`, `bsx_welcome=Hello from Go!`) as `--satdata` for the BIOS in `snes_sim`, `sim/bsx_mash.pad` into the town, `MEMSEARCH` | the welcome text is in WRAM (passed 2026-11-21: frame 1315, `$7E:9A3E` and `$7E:A1B9`) |
| News (Go) | `bsx_feed_test.go`: RSS and Atom (CDATA, entities, order), not a feed; public and private addresses; no fetch of this computer or the home network (127.0.0.1, localhost, file:, gopher:, adding such a feed); over 1 MB, endless redirects, 404; ETag/304 and at most one fetch per 15 minutes; names; the feeds after a restart; finding the feed (GitHub, Reddit, Bluesky, YouTube channel and page, `<link rel="alternate">`, the usual addresses, none); approve first, the decisions after a refresh, `{news}`, `{news:Name}`, `{latest}`, an unknown feed, cutting; the summary (YouTube's description, RSS HTML, chapters, the paragraph about the video among offers and thanks, words that only sound like an offer, cutting, after the headline in the list); the text viewer's file (two fragments at 0 and `$7FB0`, size `$8000`, header, checksum, vectors, lines and wrapping, the 900-line cut), a feed item's whole text, a news line becoming the viewer in PSRAM with autostart; the admin tab and the broadcast | all pass |
| Webhooks (Go) | `bsx_hook_test.go`: generic (a signed body as JSON, a form, plain text; waits for approval, then `{latest}`; HTML and links out of the title; the same body again one headline; no title and no text 400); turned away with 404 and nothing said (no signature, a wrong one, another body's, the key itself in a header or the address, the players' key, an unknown address, not an address, a GET), on the card and once in the admin's log; a webhook's key is not the players' key; too big 413; 30 new a minute, a body it has had not counted, again after a minute; 10 waiting at most and the shown one kept; after a restart the webhook and the bodies it has had (one played again is refused), `feeds.json` 0600, never fetched; Remove leaves no key in `feeds.json` or its `.bak`; GitHub (ping, a release, a push, a draft, an edit, a push without commits, another event, the same delivery under new delivery ids one headline, the form content type, the release notes as the text, 90 ignored events not counted, no bare key); no lockout (a sender locked out of the players' requests still delivers); 8 bodies at once, 2 per webhook; the admin tab (the card's kind, address and key, the signed example, Send a test, a strange kind, a taken name, Remove ends the address) | all pass |
| Music player, server (Go) | `bsx_radio_rows_test.go`: tinyMOD's 64 rows at 120 ms (7.68 s, as openmpt123), speed and tempo, a decimal break and a jump back (the end), a loop and a row delay, the rows file; an XM with a speed and a break, an S3M with its channel list and Axx, an IT with packed rows and a tempo slide; with openmpt123 the rows' end against its length. `bsx_radio_player_test.go`: `X-Radio-At` the station's clock, `/bsx/radio/at` before and after a song's end, an empty station 404, a bad time 400, rows served and "rows" in the line, bad file names refused, a module's rows kept when they end with its MP3 and not when they do not. `bsx_radio_convert_test.go` (game music): an SPC's names and its length to ffmpeg (`-t 125`), one without a length 3 minutes, NSF and GBS names, no libgme: not offered nor taken | all pass |
| The pages' look (Go) | `look_test.go` `TestLook`: the server's own font at `/look/heading` and no logo at first; a logo (PNG) and a font (TTF) from Look, a font given as the logo and a picture as the font refused, text refused; both served and used by the admin page and the status page (`?v=`); a WOFF2 in place of the TTF (one font file); removed, the server's own font and the cat again (its masks and icon served) | all pass |
| Article colours (Go) | `bsx_colours_test.go` `TestArticleColours`: `#rrggbb` to BGR555 and back (rounding, wrong ones refused), saved with the article, the text's 16 colours (letters on the bands, the grey) at `$1E0` of the document with byte 8 set, none without them, the form's first colours the viewer's own; `TestAdminArticleColours`: the form saves them rounded, the edit form ticked and filled, the new form hidden with the viewer's own, unticked the viewer's own again | all pass |
| An article's margin (Mesen, by hand) | the viewer's file for an article run as a ROM with `tools/bsx_mesen/prog.lua` (a magazine's picture with `PARTS`, `RXCH=40`, `BUFCH0=54`), each screen line looked at: lines 0-7 the red band, 8-11 paper, the title from line 12, the last row to 203, 204-207 paper, the buttons' band from 208 with `v`; scrolled: `^`, the picture under the band and in the margin, no line of the band twice; the magazine's contents as before; the admin page's preview (headless Chromium) the same | as described |
| A broadcast (T3) | `test_bsx_program` against the real server, not kept: READY with the game file in the RAM folder and the `.msu`'s start, another program's RAM folder gone, the `.msu` whole in a DDR3 stand-in (DONE), a track not there before it is asked for, its start streamed, played through, memory back to a 4 MB cap as it played, its loop point and start kept (no new request), a seek back to what went fetched with `Range`, nothing on the card, again: the game file from RAM; checked to fail with no eviction | all pass |
| TV schedule (Go) | `bsx_tv_test.go` `TestTV`: names refused (empty, 25 characters, the same twice), a slot, an overlap refused with the clash named, a day gone by refused, past midnight, daily (7), weekdays (6), weekly (4), a repeat past three months refused, a repeat over a slot adds nothing, on the air and next, a day's airings, a week copied to two (11 added, 3 left out), an empty week refused, kept in `tv.json`, a slot gone a month on, rename and remove; `TestTVPrograms`: a program only on a channel off before its slot and on in it, the channel's list (its week first, later today at Home with 10:00-12:00, another program on the channel, tomorrow a line), on now, the list `programs` by the slot, the schedule page (on now and the slots with the channel), the off-the-air answer with the next slot's start, a removed program's slots gone; `TestAdminTV`: the channel offered as a list, put on weekly (3 days), an overlap and an unknown program refused, a week copied (one left out), a slot off, a program only on channels, the channel removed | all pass |
| Programs at Home (Go) | `bsx_programs_test.go` `TestProgramsHome`: hours past midnight to 24:52, in the day 18:00-19:30; the directory's files for always on (0:00~23:59), on now (its block), later today (23:52~24:52) at home, another day's line not at home; the one later today a `play` line; the directory's flags without bit 2 at home; `TestPrograms`: the start in ms in the off-air answer, another day's line | all pass |
| Schedule (Go) | `bsx_schedule_test.go` `TestSchedule` (Europe/Stockholm, Thursday 22:30): on now with its end, always on, today, tomorrow past midnight, Saturday's two blocks in order, Monday, nothing a week on, the zone in the head, an empty schedule; the list `schedule` with a program and a station, the programs' first line | all pass |
| The town's week (Go) | `bsx_schedule_test.go` `TestScheduleEvents` (Europe/Stockholm, Thursday 18:00): a daily boss on each day of the week to Wednesday (not past it), here now with its HP and its next coming, a live quiz at 20:30, a challenge at 21:00 with who is in, one 10 minutes old on now, one an hour old gone, the game of the week on now with its leader; the viewer's lines: a day's heading red, "21:00 Challenge" over "  F-Zero (Alex, Bo)", a long kind before what; the list; `/schedule` 200 with the zone and the rows, 404 when off; an empty week. `TestSchedule` and `TestTVPrograms` with the new rows. By hand: the page in headless Chromium wide and at 390 px, the viewer's page in Mesen, the admin page's switch off (404, no link, `bsx_schedule_page=off` in the ini) and on again | all pass |
| Broadcast clock (Go) | `bsx_clock_test.go` `TestBroadcastClock`: an unknown zone refused, `Asia/Tokyo` set; `/bsx/clock` only with the key, `NPCK1`, the time now, 32400, the name; a Monday 10:00-11:00 block in Tokyo on at 01:30 UTC and not in UTC; the admin page refuses a wrong zone, sets `Europe/Stockholm` (in the ini and on the page), empty is the server's own; `bsx_tz=` read from the ini | all pass |
| Broadcast clock (T3) | `test_bsx_net`: `NPCK1` parsed, four refused (another tag, a time before 2020, an offset past 15 h, not a number, empty); the RTC's time 2 s on in Tokyo (the next day, Friday) and 2 s behind at UTC-5; against the real server with `bsx_tz=Asia/Tokyo`: the clock known, under 2 s off, 32400, serial 1 | PASS |
| Admin radio clock (Go) | `bsx_radio_test.go` `TestAdminRadioNow`: `/admin/radio/now` gives each station's song, how far and its length, the next song after the first's end, a station without songs not on; the page's line and bar per station (hidden when nothing plays) and the list marked for the script | all pass |
| Radio formats (Go) | `bsx_radio_convert_test.go`: with stand-in programs a module's title and a SID's name and author, the original kept and gone with its MP3, the same module twice one song, the programs' arguments (44.1 kHz, the 20 minutes, the SID's 3 minutes), no programs (which is missing; a text file), a program that fails (its last words), one that takes too long (stopped); the admin page's formats and accept list; the names in MOD, S3M, IT, MPTM and PSID headers; with the real programs (an image with openmpt123, sidplayfp and lame) a ProTracker module made in the test becomes 7.7 s of MP3 and a SID its length | all pass |
| Radio, built-in converter (Go) | `bsx_radio_builtin_test.go`: tinyMOD to MP3 with no programs (7.68 s, 44.1 kHz, about 128 kbit/s), cut at 2 s, text, a cut module and nothing give errors and the next file works, four at once, past its time stopped; WAV of 16 bits stereo 22050 Hz, 8 bits mono 11025, 24 bits 48000, float, 32 bits to MP3 of their length; 5 channels, ADPCM, 12 bits and no data refused; with no programs the radio takes modules and wav (not sid or ogg), lists them and gives a module its title. On 32-bit ARM (interpreted) one second of a module, a short WAV and an error. Also run as `GOARCH=arm GOARM=7` under qemu | PASS |
| Radio, modules (Go) | `bsx_radio_modules_test.go`: the silent frame parses (417 bytes, 44.1 kHz); a station of an MP3, tinyMOD and an MP3 from a second before the first one's end: v=2 gives a's last frames in `MP3 ` records, one `MOD ` record (from 0, tinyMOD's 7680 ms, its file, the module) and b's frames after the clock passed it; without v=2 a's frames, exactly ceil(7680 ms / 26.1 ms) silent frames, then b; the handler's v=2 begins `NPA2`. `bsx_radio_player_test.go`: tinyMOD added is a module (`.xmp`, 7.6-7.8 s, its name, its file as it came, no rows), its at line ends `mod` | PASS |
| T3x radio modules | `test_bsx_radio` (fake server, station 4): raw MP3 with no `NPA2` plays; a `MOD ` record libxmp cannot play is its 100 ms of silence (fed a byte at a time); a record of 2 GB stops the records; v=2 with tinyMOD (7.68 s) then an MP3: the module loud for its 338688 samples, the MP3's tone right after; at 3.5 s the song is the module and its rows packet has state 2, 4 channels, order 0, row 28-30, C-2 (25) with instrument 1 and no volume on rows 24 and 32 | PASS |
| Broadcast list (Go) | `bsx_programs_test.go`: folders to programs (one game file, its `.msu` and tracks in number order, not another game's track or other files; a folder with two games or none is not one), the md5 id and size; always on: the line to pick with `play SNES <id> BS_Zelda_1`; Sunday 18:00-19:00: before, a plain `today 18:00` line and "Next today 18:00", on with "On until 19:00", `{programs}`, the settings read back; HTTP: wrong key, unknown, the manifest, a file whole and with Range (206), files outside the program 404, after the end no manifest but the files for 3 hours, then 403; off the list gone from the town and HTTP; a building with the list gives the index line. Admin: upload a `.bs`, its MSU-1 files to it, refused (MSU alone, a text file, the same program twice), the page, title and times saved, a time without its end refused, Remove, `..` refused | PASS |
| T3x program | `test_bsx_program`: the manifest (good, CRLF, twelve refused: not ours, no files, the game not first, a `.txt`, `../`, a folder, hidden, `:`, a sign, a tag with a space, a field short, empty; 300 files), the folder name (`:` and `/\\*?`, dots at the end, empty, cut at a whole letter); with `NP_BSX_SERVER` the real server: a program of four files (3.8 MB) fetched into `Programs/Test  Game/` byte for byte with its tags, again nothing fetched, a changed file on the server fetched alone, a cut file going on from its `.part` (Range, then no `.part` left), at most 8 writes to the card for it, an unknown program, a wrong key, stopping within 3 s, off the air with the server's times and its next start in ms (12 hours on, not in the message); streamed (8 MB/s): a game file and a 40 MB `.msu` READY after the game and 16 MB, its tracks 1 and 2 (no 3), track 1 not there yet, the `.msu` into a DDR3 stand-in as it comes, track 2 asked for then and ready before the rest of the `.msu` (fails when the track may not go first), its start and its end with zeros after, zeros past what is there, all of it the server's in DDR3 with the 8 MB gap at `0x22000000` untouched, at most 48 writes; the second time READY with nothing fetched and DDR3 filled from the card | PASS |
| Admin (Go) | `admin_test.go`, `bsx_town_test.go`: local and public addresses; from a public address no page, no login and no change even with a session; wrong passwords then the wait; a form from another origin; the session after 12 h; publish (buildings added, removed, the empty row), undo, satdata without an import, a bad season; the audit log; SatellaWave import (no map, `../` and lower case names, other files, a zip, too large a file, remove); games (`.bs`, `../`, `.exe`, a duplicate, an unknown core, delete outside the folder, delete); the town's validation, history of 10, `{rooms}` with and without names, the broadcast following town.json, the rooms and the source | all pass |
| T5x server | the MiSTer with `bsx=server` and a server with `/bsx` | the town shows the server's welcome text (passed 2026-11-21: a test server on a PC) |
| Boss fight (Go) | `bsx_battle_test.go`: `TestBattle` (the classic fight as it was: the armory first, each player first in their party, the numbers, secrets by hitting, Power up then Cataclysm, enraged below half, knocked out and Life, items, Guard, Scope, `/bsx/vote`, the victory's damage, rank and shards), `TestBossMechanics` (each preset valid; absorb, a charge broken and its stagger, a barrier broken by the other kind, silence, the mark, a trigger once and the brink, the coils' shield and heal broken by their weaknesses, blind, dispel, counters, scope), `TestArmory` (the armory before the boss comes: buy, a hero, no fight yet; the free gear, buying, the stats in the fight, the catalog part, the admin's catalog checked, a victory's shards and the boss's item), `TestAdminBossLook` | all pass |
| Magazines (Go) | `bsx_scans_test.go` `TestScanImport`: natural order, the kinds by their first bytes, a CBZ out of order with what is not a page (`Thumbs.db`, `__MACOSX`, a `.txt`, a picture of 8 px and one of 12001 px), a CBT, a ZIP holding a CBZ (one more step down left out), a PDF of JPEG pages, one picture, no pages, not a magazine; `bsx_scan_pic_test.go` `TestScanEncodePage`: the reading level's header, paper as tile 0, the tiles in the order first used, the palettes 1-7, within 14 banks, a page of noise made narrower to fit; `bsx_mags_test.go` `TestMags`: the title and issue from a name, taken in and made (3 pages, the source gone), the packet (`NPMP`, the overview, the level at a multiple of 32), marks (none without a title or off the pages, in page order), a mark's text packet (3 lines with the blank one, one file for the one mark with text, 1000 lines at most), the shelf's line and `{magazines}`, the reader's document (`NPM1` at `$B000`, the marks with their text's channel, the channels read from the disk, the first fragment `$4000`), a mark added (the pages' and the text's channels kept), a text changed (a new channel with it), Try again refused without an error, the inbox (an old file taken in, a fresh one waits, a `.refused` one stays), a file that is not a magazine, removed. `admin_mags_test.go` `TestAdminMags`: the upload with no token, the token after the file and a wrong token 403; no file; one taken in and made; 70 MB taken in to the disk; the section (title, issue, states, the marks editor's data, Try again); title and issue saved, 29 characters refused; a mark drawn, one without a region refused, changed; the pictures (scan, reading level 800 wide, overview; a page, a view and a magazine not there 404); the status; Try again; with a stand-in Tesseract the languages offered and the text read and joined (63 characters), a language it has not refused; unmark; remove; Satellaview off. `TestOCRText`: the paragraphs and a broken word, the region scaled 3 times. `bsx_mags_pc_test.go` `TestMagPackage`: a package made (`npmag.json`, pages, valid packets, no work files left), taken in with a packet changed in it kept as it came (nothing made), from another make its packets made again, a page missing refused and a name out of its folders not written; `TestMagSplit`: a ZIP of two magazines with a cover and a note (two, in name order), a tar of two, one in a ZIP (read from there), pages with an archive among them (not split), no folders left, on a server two magazines made and the collection gone; `TestMagazineTool`: a collection, a magazine and a file that is not one dragged together (three packages, exit 1, what it says), a package again left, no work files left, no files; `TestAdminMagsSeveral`: a package and a magazine in one upload, both made With `NP_SCAN_SAMPLE` (`TestScanImportSample`, `TestScanEncodeSample`) the owner's own magazine: every page | all pass |
| Magazine reader (Mesen) | the rig (a server with a 108-page magazine on a building's shelf, the BIOS walked there, the line picked), `DUMPAT` frames' VRAM, WRAM and PSRAM checked against the page's packet (each place of the window: its tile's 32 bytes and palette) | the overview with its frame and the percentage; A at the top left, then right 100 frames and down 100: all 957 places of the window right each time (seen 2026-11-27); R: page 2's overview (Mesen goes on with the file it was sending before it takes the new channel: up to one page's packet; the MiSTer starts the new channel's file at once, 16.1); Select: the list, a mark on the same page read at its centre, its text with Y, back; a long text scrolled by line and by screen; the page whole: no percentage and no new start; a mark in the middle of page 1 at 36%: the window filled in as the tiles came (all 957 right at the end); a mark on page 5: page 5, then reading at it (all 957 places right) |
| Magazines (MiSTer) | a magazine uploaded to the server on a Raspberry Pi, read in the town on the MiSTer | works (the user, 2026-11-27) |
| Levels (Go) | `bsx_levels_test.go` `TestLevels`: a fight's worth (victory, what one did, a boss above and below, a tenth at least), the fights a level takes (1.1 at 1, 2 at 10, 4 at 30, 10 at 90), two levels gained at once from 5, 99 the top; a fight to the end against a boss of level 10: XP for the one who hit (a level) and the one who did nothing, the level on the news line, `{me}`. `TestLevelNumbers`: the table between its points, a blow on 5 and 50, the material's spell example (1570), a boss's blow on 5, the HP suggested on 5, 20 and 99, defence, level 5's stats (a Hybrid: 120/30), a Knight on 30 (1750/105), a fight with everyone on level 30 (its HP, the packet's level), levels out of range. `TestAdminLevels`: a boss sent on level 20 with everyone on 10, the card's HP for its level, the send form's HP from the level, its fight's level changed (everyone's back to their own), level 0 refused, a player's level set, below 5 refused, the Players' levels | all pass |
| Shards (Go) | `bsx_shards_test.go` `TestBossShards`: an escape with nobody looking (the server's own look at the fight): the one who hit a third of 10 + 30, no win, no item, the one who did nothing none, paid once; `{me}` of a guest with shards; the boss's page begins with the player's shards, not for one without | all pass |
| Boss comes back (Go) | `bsx_boss_again_test.go` `TestBossComesBack`: a repeat it does not know, weekly from a Thursday 20:00 in summer time: defeated with "It comes back Thu 20:00", still defeated 15 minutes on inside its time, at its end the next Thursday 20:00 in winter time (2 hours, all its HP, no hitters, a new revision, its secrets hidden, the news line); daily with its secrets kept after an escape (the next day); once stays defeated; Again at once (as long as before, secrets kept) and in 5 minutes for 3 hours (hidden), out of range refused. `TestAdminBossComesBack`: sent for a day and hour two days on that comes weekly, a start more than a week on refused, Comes back every day, the card (Comes back, no Again while coming; Again once defeated), Again for an hour | all pass |
| Wardrobe (Go) | `bsx_wardrobe_test.go`: `TestWardrobe` (no boss: ARMORY alone, the program "Armory", phase 1 without HP, the player in place 0, the stats line; a hero in its colours and gear without a boss, kept on the record and after a restart; coming: the boss shown; in the fight no new colours; the victory for those in it with "A: to the armory" on its line, the wardrobe for the others; A on the victory: the wardrobe at once; for all after 10 minutes), `TestHeroLooks` (16 palettes, the first as drawn, the others changed, the clear colour and outline kept, no two alike) | all pass |
| Own art (Go) | `bsx_bossart_test.go`: `TestBossArtRoundTrip` (both drawn bosses' frames and the battlefield out as PNG and in again pixel for pixel, the marble and its palette kept; a 640 x 480 picture of noise within 200 x 136, 4 palettes and clear outside its shape, one frame alone, an 800 x 600 battlefield within 512 tiles; not a picture refused), `TestAdminBossArt` (the view without a boss, the page's window and links, the download's name, own frames swapped in, the look its own, the program's parts 0 and 5 the own battlefield and frames, back to the drawn one) | all pass |
| The duel (Go) | `bsx_duel_test.go` `TestDuel`: the lobby, a challenge seen, declined, accepted; the count; a command before the bar is full refused; a spell: its caster sees which, the other's packet only that one is cast (no name in it); Reflect sends it back on its caster; Protect and Shell halve; a KO: over, won/lost, Elo +16/-16, the ranking, shards; the lobby again; one who leaves loses; the time limit by HP; `TestDuelPace`: every pair of heroes on levels 5, 20, 50 with the free gear that suits them (10 duels a pair; 20 with NP_DUEL_SIM): 1.5-2.1 minutes, each hero 41-63 % of its duels won | all pass |
| The duel's effects (Go, Mesen) | `TestDuelFX`: the part's head, 6 records, the frames (8, 8, 8, 4, 6), each pixel and colour again from its PNG, the cast flash the fight's; a duel's program with it, a boss fight's with its own; `TestDuel`: the duel's id, a new one for the next duel, its deeds from 0; `TestDuelIDs`: the count kept across a restart. Mesen (the rig, two duels): Fire, Attack, Reflect (the pane), the bounce on Mesen then Ice on Bo with 69, Protect, Shell, Guard in front of Bo, Attack, the second duel's first blow (Attack 65 with its slash) | all pass |
| The duel (Mesen) | `DUEL_OUT=dir go test -run ZZDuelRig` (the duel's own packets for Mesen: the lobby, Bo's challenge, the count, full bars, Bo casting, his Fire, Mesen's blow, Reflect, his Ice sent back, a KO, the results) and the rig with `LCH=16204` | the lobby (Bo 14 143 1000, Cy 9 113 1000, A: challenge), challenged (Bo yellow, A: accept B: decline), the count (Mesen against Bo), 4:55 left, the bars, the commands with the hand, "casts" with its progress (no spell named), Fire 68 on Mesen, Attack 68 on Bo, Reflected 69 on Bo, Bo knocked out, You win, Rating 1016 +16, Shards +27, Time 0:17 (seen 2026-11-28) |
| The heroes (Go, Mesen) | `TestHeroTraits`: each hero's stats against one without a lean (its numbers, the knack, -1 to +2 in all, Cael more HP, Veyra more MP and MAG), another hero in the armory: the stats at once; the formulas' tests with the heroes alike (`noTraits`); `TestFightPace` with them (3 and 5 runs); Mesen: the hero list's lean and knack for Veyra, Brann, Astra (seen 2026-11-28) | all pass |
| Refining (Go) | `bsx_refine_test.go` `TestRefine`: the steps' costs (Flamebrand 30 and 810, a free item 20, a boss's own 60) and levels; the Great Axe on +2 and +9; a weapon +9 hits harder up there; the shards by level; the command: +1 on level 5, +2 refused on 5 and without the shards, allowed on 15; not theirs refused, in the fight refused; the packet's steps, stats and power; the catalog's power and base | all pass |
| The results (Go, Mesen) | `TestFightResults`: a first blow, three minutes, the last: 180 s in the packet, the level; `TestWardrobe`: "A: to the armory" on the line, A gives the wardrobe at once; Mesen (`go test -run ZZFight2`, the victory's packet with 4:37): Victory, Time 4:37, Damage, Rank 2 of 4, Shards +48, XP +133, Level up: 6, A: to the armory, no bars (seen 2026-11-28) | all pass |
| The armory's page (Mesen) | `FIGHT_MECH=wardrobe` (Mesen on level 15, 300 shards, the Great Axe +1 worn), `PRESS` | the page over the whole screen on the marble; the hero's stats; WEAPON: Great Axe +1, its list (7 rows, +1 WORN); the info: STR+9 SPD-3, ATK 18, Y: refine +2 for 168 shards (the server's cost); the hero list with Left/Right colours; the armory's packet then the fight's: the battlefield, the boss and the windows back as they were (seen 2026-11-28) |
| The drawn art as files (Go) | `bsx_artfiles_test.go` `TestArtFiles`: 28 pictures; in again: heroes.bin, fx1.bin, fx2.bin byte for byte, every picture pixel for pixel, the pulse (step 0 as drawn, step 4 brighter); a hero with a colour gone and a new one: one place of its palette changed, the others' palettes as they were; another size refused | all pass |
| Own art (Mesen) | `FIGHT_SCENE`, `FIGHT_IDLE`, `FIGHT_ATTACK` (PNG) with `go test -run ZZFight2` and the rig | a photo as the battlefield and the seraph's downloaded frames with red and blue swapped show in the fight as made, the marble below kept (seen 2026-11-28) |
| One life (Go) | `bsx_onelife_test.go`: `TestOneLife` (down a minute and still down, the line; a Phoenix Down not on one who is up, on a friend down: a quarter of the HP, one fewer, the packet's count; all down: the party has fallen, entering again does not bring them back, the boss keeps its HP, a new player may go in; `hurtScale`), `TestOneLifeBase` (an old base gets its Phoenix Downs); `TestFightPace` with one life: the simulated players throw Phoenix Downs, then Life; every boss on levels 5, 20, 40 for one, two and four won every time | all pass |
| One life (Mesen) | `FIGHT_OUT=dir go test -run ZZFight2` (Cy knocked out, Mesen ready at q15), `prog.lua` with `PRESS` (down, down, A, down x3, A) | Items: Potion 3, Tonic 2, Scope 0, Fenix 2; Fenix picked: "Phoenix", "Pick one" (seen 2026-11-28) |
| Battle music (Go) | `bsx_fightmusic_test.go` `TestFightMusic`: none, a library boss's song for no boss refused, not an MP3 refused, the event's (mark 1), its own over the event's (mark 3), a rush's stages (the event's, Frost Lich's own, the event's), none sent: the first boss's own, none at all; the fight's packet 506 bytes with flag 4 and mark 1; the song gone with its boss; the arena's flag (byte 333) off and on; the radio's stations 255 and 254 stream the MP3s, 254 404 when the arena is silent | all pass |
| The live board (Go, Mesen) | `bsx_boardlive_test.go` `TestBoardLive`: the file's six and ten places and its channel, the packet on `$3F4D` (its lines as the file's, its mark the same for the same board), after a message and an "I'm in" the new message first, "2 in" and another mark (fails without the change). Mesen (the viewer as a ROM, `LCH=16205`, `BUFCH=58`): the board as downloaded, then a packet with Dee's message, Dee in and Eve's challenge: all three on the open board | all pass |
| Fast channels in a group (Go, T3) | `bsx_fastmore_test.go` `TestFastMore`: without `more` the one asked for; with it the ones after it until about 256 KB (a 300 KB one ends it), not past the group, a group of one alone (fails without the change). T3 `test_bsx_net`: asked with `more=1`, a group of three from one answer, the next two not asked again, a non-fast channel in the answer not held (fails without the change) | all pass |
| The fight's start (Mesen) | `tools/bsx_mesen/prog.lua` with `PARTDELAY=90` (a part 1.5 s after it is tuned, as over the network) and Mesen's RAM random at power on (`RamPowerOnState` Random), three runs: the battlefield under "Loading 2/7 ..." (no black screen), "Joining...", then the armory (the boss in town, the player in the armory); before the fix the same three runs showed "The next boss", heroes and numbers astray and no armory, and with zeroed RAM (the rig's default) neither showed; a whole fight to the victory and the duel with random RAM as before | as described |
| Battle music (Mesen) | the fight and the duel rigs (`FIGHT_MUSIC=`, `DUEL_MUSIC=` an MP3) with a `.msu` and `-61695.pcm`/`-61694.pcm` beside the ROM, WRAM read at the shots: the fight plays (state 3, MMARK 1); with the mark 7 in the packets from q10 on it asks again and plays (MMARK 7); the duel: in the lobby none asked (state 1), in the duel track `$F0FE` playing (state 3); screens as before | as described |
| Boss rush (Go) | `bsx_rush_test.go`: `TestBossRush` (Then checked; every boss a part; the run from the first into the fight; a fall: the next boss with its look, mechanics and all its HP, the packet's 436/437 and line, a quarter back, the one knocked out up, statuses gone, its move in 12 s, the shards paid, the news line; the victory; the run 3 of 3 in 300 s scoring 2400, the ranking, the town's list; coming back from the first boss; with cards members only; an escape to the last fall), `TestAdminBossRush` (sent with Then, the card, the tab, the ranking's row, Clear, a boss alone after a rush) | all pass |
| Boss rush (Mesen) | `FIGHT_OUT=dir FIGHT_MECH=rush go test -run ZZFight2`, then `prog.lua` | Seraph Vorn falls (Defeated!, its dissolve), the Abyssal Throne comes in its place and fights, falls, Seraph Vorn again; the victory with the three bosses' shards (150), XP and the Deep Pearl, "VICTORY! Level 7!" (seen 2026-11-28) |
| Wardrobe (Mesen) | `FIGHT_OUT=dir FIGHT_MECH=wardrobe go test -run ZZFight2`, `prog.lua` with `PRESS` (up x4, A, down, right x3) | no boss shown; "Veyra Red" worn; the HERO list with the colours on the hand's row and the worn one's, "Left Right: colours"; place 0 Brann in green, blue, grey as Right is pressed; in the fight three Cael in blue, green and steel, only the knocked out one dark (seen 2026-11-28) |
| Levels in the program (Mesen) | `FIGHT_OUT=dir go test -run ZZFight2` (the boss on level 8) and the program as a ROM with `tools/bsx_mesen/prog.lua` (`PARTS`, `PKTS`, `BUFCH=46`, `QUIET=28`) | the armory: "Level 5" over the shards; the party on level 5 (120 HP, 30 MP); a knocked out one's 0 red and kneeling; the victory: XP 133 under the shards, the top line "VICTORY! Level 6!" (seen 2026-11-28) |
| Fight pace (Go) | `bsx_battle_sim_test.go` `TestFightPace`: each drawn boss on levels 5, 20 and 40 with the HP for its level against 1, 2 and 4 simulated sensible players on its level (spells on what bites, parts first, Cure, Life, Potion; 250 ms steps of the fight's own time), three fights each (`NP_FIGHT_SIM=1`: five, printed) | won every time, 2-8 minutes on average, at most 11 of its moves a minute against one, at most 3 knocked out a fight for one or two (measured 2026-11-28, alone/two/four: level 5 Classic 4.0/3.1/2.8 min, Seraph 3.0/2.3/2.2, Abyssal 5.4/4.3/3.7, Warden 4.7/3.3/3.3; level 20 3.6-6.0 alone, 2.5-4.2 for four; level 40 2.9-4.9 alone, 2.1-3.5 for four; before levels on 1000 HP: Abyssal not won alone in 20 minutes, 300 HP 0.2 min for four) |
| Boss fight (Mesen) | `FIGHT_OUT=dir FIGHT_MECH=seraph\|abyssal go test -run ZZFight2`, then `prog.lua` with `PARTS`, `PKTS` and `PRESS` | the armory's lists, prices and stats; buying; the phases' names, states, the break gauge, statuses; the hand on the coils; effects and numbers on a part; the callouts' window; the victory with shards and the found item (seen 2026-11-23) |

### 16.7 The BIOS's save: the player's name from `netplay.ini` (Main `support/snes/bsx_save.cpp`)

The BS-X BIOS asks a new player for a name and keeps it in its SRAM, which
the core saves as the game's `.sav` only with Autosave or "Save Backup RAM";
without them the BIOS starts as new each time and asks again. Main writes the
name from `netplay.ini` into that save before the core mounts it, so the BIOS
has the name and never asks (it goes from "Welcome to Satellaview." to the
town).

- **When:** a BS-X game (a `.bs` file, or a BIOS loaded on its own, by its
  header) in the SNES core's game slot with its save mounted and `bsx=` not
  `off`. Main's file hook (`netplay_note_file`) runs before the load; the
  core reads the `.sav` after it.
- **The progress goes with the player:** every BS-X game has its own `.sav`,
  so Main keeps a list of the BS-X saves it has seen
  (`/media/fat/netplay/bsx_saves.txt`, gone ones dropped). The newest valid
  record among them (a game played since, saved with Autosave or Save Backup
  RAM) goes into the loaded game's save: the record and its copy (0..5FFFh);
  the rest (6000h-) stays the game's. A blank save gets it too, before
  anything is made from the BIOS.
- **The save** (the BIOS's code: `$80:C8F7` checks, `$80:C9AA` seals): 32 KB,
  the SRAM `$10-17:5000-5FFF` in order. The record is 0..2FFFh: `SG`, the
  checksum's complement at 2, the checksum at 4 (the 16-bit sum of 0..2FFFh,
  bytes 2..5 counted as `FF FF 00 00`), the name at 6, a copy at 3000h (the
  BIOS takes it when the record is damaged).
- **Which name:** the one the server shows: the member card's (the server's
  answer to the login, so a name another member has becomes the variant it
  gave, `Alex2`), else `name=`, else `MiSTer-xxxx`. The BIOS never asks.
- **The name's bytes:** full-width Shift-JIS as the BIOS's name entry makes it (`Ａ` =
  `82 60`, `ａ` = `82 81`, `０` = `82 4F`, space `81 40`, `.` `81 44`, `-` and `_`
  `81 7C`), at most 10 characters (the BIOS's limit; netplay names are at most
  12, so a longer one is cut here), then zeros to 1Bh.
- **A valid record:** the name changes (when it differs),
  with the checksum and the copy. **Missing or blank** (no file, empty, all
  `$00` or all `$FF`) with no record to share: the record the BIOS makes for a
  new player, built from the BIOS file
  as the BIOS builds it (`$80:C957`: zeros, the money and two pointers from
  `$94:BCFF`, six words from `$80:C95F`, the tables from `$81:C5D7` and
  `$80:C5BC`, "SG"), with the name. Main checks the BIOS's code at those
  places first; another BIOS gets no record (it asks as always). The BIOS file
  is `bsx_bios.rom` next to the `.bs` game, else in the core's games folder
  (as Main loads it), or the game itself; a game in a zip gets no new record
  (Main may boot the zip's BIOS). **Anything else** (another size, a damaged
  record, a save that cannot be read) is left alone. Written whole, then
  renamed, the folder flushed.
- **Checked in Mesen** with the English BS-X BIOS: the record Main builds is
  the BIOS's own after its name entry, byte for byte; booted with it, the BIOS
  goes to the town without asking, and after the town the SRAM equals that of
  a player who typed the name, apart from the name and the checksum.

| Test | What | Pass |
| --- | --- | --- |
| T3x save | `test_bsx_save` (with `NP_BSX_BIOS=` the BIOS and `NP_BSX_REF=` the record the BIOS made in Mesen: also the real one): the name's bytes, 10 characters, the checksum by hand, a new record from a made-up BIOS with the BIOS's code (and with a copier's header), another BIOS refused, the name changed and the rest kept, a shorter name over a longer one, blank saves, no BIOS, a damaged record, another size and an unreadable save left alone; the newest record shared (the list, the game's own rest kept, shared and named, a blank game, no name, junk and a damaged record not taken, a gone save off the list); `udp_harness bsxsave`: through Main's file hook, the BIOS from the core's folder or next to the game, the save under `saves/SNES`, `bsx=off`, no `name=`, no save mounted, another slot, another game, another BS-X game gets the newest record | all pass (with the real BIOS: Main's record is the BIOS's own) |
| T5x save | the MiSTer: a `.bs` game without a save, `name=` in `netplay.ini` | the BIOS has the name, no name entry (passed 2026-11-23: the user's name in BS-X) |

### 16.8 The broadcast list: programs for one player (server `server/bsx_programs.go`, Main `support/snes/bsx_program.cpp`; ROADMAP 5d)

Satellaview games (`.bs`) and SNES games with MSU-1 (`.sfc`/`.smc` with their
`.msu` and `.pcm` files, such as the BS Zelda dubs) on the server, each in a
folder of `bsx/programs/`, on the air always or at set times. One player:
netplay refuses BS-X and MSU-1 (10.2); playing a `.bs` together is B2, after
this.

- **A program** is a folder with exactly one game file (`.bs`, `.sfc`, `.smc`)
  and the MSU-1 files named after it: `<game>.msu` and `<game>-<n>.pcm`
  (other files are not part of it). Its id is the game file's md5 (32 hex
  digits). Names: no path, nothing hidden, at most 120 characters; at most
  256 files and 200 programs. The files are listed game first, then the
  `.msu`, then the tracks by number.
- **Settings** in `bsx/programs.json` by folder: a title (at most 60, the
  folder's name without one), times (the radio's blocks: days and hours in
  the server's time zone, an end at or before the start past midnight; none:
  always) and "off the list".
- **The town:** `{programs}` in a text is the titles on now ("No program on
  now."). A building with the list `programs` shows first the line
  "Schedule" (below), then what is on now, to
  download (its line's text: until when, and the size), then what comes
  later today as lines to book, then what comes within a week as plain lines
  (`Sun 18:00 <title>`; the BIOS shows a file only on its day), in time order.
- **The BIOS's Home** (ROADMAP 5d P6; seen in Mesen 2026-11-26): the
  directory's files "at home" (flags bit 2 clear) are in Home's "Receive
  Program" ("Scheduling a transmission"), with the hours of their day and
  start and end fields beside the name (the BIOS shows them in a building's
  list too). A program on now and one later today are at home: on now with
  its block's hours (always on: 0:00~23:59), later today with its block's
  (one past midnight to 24-26, as St.GIGA counted: `23:52~24:52`); both are
  `play` lines in the matchmaker's index (`<LCI> play SNES <id> <folder with
  _ for spaces>`). Receiving one at Home tunes its channel as in a building:
  Main fetches it. One picked before its time is booked: the server answers
  "off the air: on <when> (<its start in unix ms>)", Main shows "Booked:
  <name>, on <when>, it starts by itself then (keep the BS-X on)" and starts
  its fetch when the broadcast's clock (`/bsx/clock`, else its own) reaches
  that start, as long as the BS-X runs (another game loaded drops it). The
  BIOS itself does not wait for the hours (in Mesen it received one of later
  today at once).
- **The channels** (TV schedules, ROADMAP 5d P7, `server/bsx_tv.go`): a
  channel is a building's own plan, day by day: slots of a program on a day
  from an hour to an hour (an end at or before the start runs past
  midnight), dates and hours on the broadcast's clock, as far ahead as the
  owner likes. At most 12 channels (names of 24 characters, no `{ } :`),
  1000 slots each; a slot over for a day goes by itself. Kept in
  `bsx/tv.json`. A program is on the air while its own hours say so (always,
  or at its times) or a channel has it; set to "only when a channel has it"
  (`sched` in `programs.json`) only then. A building's list `tv:<channel>`
  (12 hex digits) shows the line "Schedule" (the channel's week from today
  as a page), then the channel's slots from now through a week in time order
  (at most 24): on now to download, later today to book (at Home with their
  hours), other days as lines (`Sat 10:00 <title>`). The list `programs` and
  the schedule page count the channels' slots too (each program once there;
  the page names the channel). A program off the list is left out; a
  removed program's slots go. The off-the-air answer's next start is the
  nearer of its hours and its slots; past a week the town says `2 Dec 18:00`.
- **The TV schedule on the admin page** (Programs, tab TV schedule): "Put a
  program on" (program, day, from, to, repeat: only that day, every day,
  every weekday, every week, until a day at most three months on; nothing is
  put on when one day overlaps the channel's slots, and the message names
  the clash), the channel's week (seven days, today marked, the one on now in
  green, each slot with Remove; "Add on this day" fills the form's day) or
  its month (cells with up to three slots, a cell opens its week),
  Previous, Next and Today, "Copy this week to the next N weeks" (1-8; what
  would overlap is left out and counted), and the channels (rename, remove,
  add; which buildings show each). Titles stay on one line with "...": a
  long one rolls sideways and back while its slot is pointed at or focused
  (not with reduced motion; the full title is its tooltip). The page keeps
  the channel, the view and the day shown in the browser.
- **HTTP** (the players' key, like `/bsx`): `GET /bsx/program?key=&id=` gives
  the manifest while the program is on (403 "off the air: on <when> (<ms>)"
  otherwise; 404 unknown or off the list): `NPP1`, `title\t<title>`, then
  `file\t<name>\t<size>\t<tag>` per file (tag: size and modification time
  in hex, `<size>-<unix>`). `GET /bsx/program/file?key=&id=&name=` gives one
  of the manifest's files with Range (`http.ServeContent`), while the program
  is on or within 3 hours after it was (a download begun near the end ends).
- **The admin page** (section Programs): the list with kind, size and on the
  air now or next; per program the title, Always or times, off the list, and
  Remove (deletes the folder). Uploads: a game file starts a program (its
  folder named after the file; one at a time; not over an existing one),
  MSU-1 files alone go to a program picked; at most 64 MB a request. Larger
  sets are copied into `bsx/programs/` on the server (the page gives the
  path) and are on the list at once. The server's clock is shown.
- **A broadcast or kept** (ROADMAP 5d P8; the user 2026-11-27: "då
  försvinner poängen lite med broadcast ... man bloatar ner sitt sdkort med
  media"): by default nothing of a program goes on the SD card or a USB
  disk. Its game file goes into `/tmp/bsx_program/<id>/` (tmpfs, RAM: 246 MB
  on the MiSTer, about 420 MB free; another program's folder there is
  removed when one starts), the `.msu`'s first 16 MB into memory and, once
  the game gives its place, into DDR3 with the rest straight after it (the
  zeros past what is there as below; a new place gets the start again and
  the rest from the server). A track the core plays is streamed from the
  server into memory a megabyte at a time (`Range` from where it plays, 8 MB
  ahead; the core waits for a sector not there yet as below): at most 64 MB
  of tracks, what was played going first (other tracks', then behind where
  it plays), never the track's first megabyte nor 2 MB from its loop point
  (the `.pcm` header: `MSU1`, the loop in samples; offset 8 + 4 x loop), so
  a loop plays on at once; a seek to what went is fetched from there. Played
  again it comes from the server again (the game file from RAM if it is
  still there). `netplay.ini bsx_keep=on` keeps them on the card as follows
  instead.
- **Main, kept** (`support/snes/bsx_program.cpp`): picking an on-air line in the
  town (the BIOS tunes its channel; the index says `play`) starts a fetch on
  a thread of its own into `<the SNES games folder>/Programs/<title>/` (the
  title as a folder name: no characters FAT refuses, no dots or spaces at the
  end, at most 60; "Program" when empty). The manifest must be one: `NPP1`,
  the game file first (`.bs`/`.sfc`/`.smc`), then only `.msu` and `.pcm`,
  plain names (no path, nothing hidden, nothing FAT refuses, at most 120),
  digits for sizes, letters, digits and `-` for tags, at most 256 files.
  Each file is kept with its tag in `.netplay-tags` in the folder: a file
  with the same tag and size is not fetched again; a file is fetched into
  `<name>.part` (its tag noted first), so a cut one goes on with `Range:
  bytes=<have>-` (a 200 instead of 206 starts it over) and is renamed when
  whole. Files are written a megabyte at a time (the MiSTer mounts its cards
  `sync`: 8 KB writes went at 0.45 MB/s, 1 MB ones at 5;
  `research/msu-stromning-och-klockan.md`).
- **Streamed** (5d P5): the game starts as soon as its file and the `.msu`'s
  first 16 MB are there. The OSD shows "Getting <title>" and "<n> of <m> MB"
  (of that start) every second; then Netplay is set to Off (one player) and
  the game loads as a file picked in the OSD (a `.bs` with the BIOS in the
  games folder). The rest comes while it plays, on the same thread:
  - **The `.msu`** goes into the core's MSU-1 data in DDR3 (`0x20600000`, the
    core's 8 MB gap at `0x22000000` skipped, as `user_io_file_tx` loads it)
    as it arrives, from the card first for what was fetched before; what is
    not there yet reads as zeros (a black picture, never a fault). The core
    is not held in reset for it (no download on index 3): the game runs.
  - **A track the core asks for** is fetched first and kept 8 MB ahead of
    where it plays (fetched first again when less than 4 MB is left); it is
    mounted once 1 MB of it (or all) is on the card (the core's audio busy
    holds the game meanwhile), and a sector not there yet is asked for again
    at the next poll (the core waits for it).
  - Then the rest of the `.msu`, the rest of that track and the other tracks,
    so that next time all of it is on the card (then the `.msu` goes to DDR3
    from the card while the game starts). A file that stops is tried again
    after 2 to 30 s; the game plays on with what it has.
  - Loading another game stops the program (what it has stays). A program
    started from the OSD later loads as any MSU-1 game.
- **Errors** (before the start): off the air (with when it is on next), not
  on the server any more, the key, no answer, a file that stopped ("pick it
  again to go on"; its `.part` stays). Loading another game while it fetches
  stops it (what it has stays).
- **Rights:** Nintendo's games and the dubs are the owner's: only on their own
  server, never in a release.

### 16.9 Scanned magazines: the shelf and the reader (server `server/bsx_scans.go`, `bsx_scan_pic.go`, `bsx_mags.go`, the reader `server/bsxview/reader.s`; ROADMAP 5f, `research/tidningar-i-staden.md`)

Real magazines, scanned, read on the SNES: a building's shelf lists them,
picking one downloads a reader (as a program, into PSRAM) that streams the
pages. Only magazines the owner has; nothing of them goes into a release.

- **What comes in** (`scanImport`): one file, from the admin page or dropped
  into `bsx/magazines/inbox/` on the server (looked at when the server starts
  and every minute; a file changed in the last 30 s is still being copied
  and waits; one the store refuses is renamed `<name>.refused` and left
  there). Its kind is read from its first bytes, not its name: ZIP (CBZ),
  RAR 4 and 5 (CBR) and TAR (CBT) read by the server itself, 7z (CB7) with
  `7z` installed, PDF (the JPEG pictures in it, in order; `pdftoppm`, if
  installed, for a PDF without them), or one picture (JPEG, PNG, GIF, WebP).
  An archive in the archive is opened one step down (a ZIP holding the
  CBR); deeper ones are left out. Pages are the pictures, in the natural
  order of their names (`page2` before `page10`, case ignored); `__MACOSX`,
  hidden files, `Thumbs.db`, `desktop.ini`, `.nfo`, `.txt` and `.xml` are
  left out, as are pictures under 16 or over 12000 pixels a side. At most
  999 pages (three digits on the SNES), 100 MB a page, 2 GB unpacked. None:
  "No pages". A **collection** (a ZIP, RAR or tar holding two or more
  magazine files, archives or PDFs, and fewer than three loose pictures)
  becomes one magazine each, named after its file, in line to be made (the
  collection's own entry goes; at most 200); one magazine file alone in a
  ZIP is read from there.
- **A package** (`.npmag`, made on a PC, below): a ZIP with `npmag.json`
  (`format` 1, `encoder`, `title`, `issue`, `source`, `pages`), the pages as
  `pages/0001.<jpg|png|gif|webp>` on (stored), and the packets as
  `snes/0001.npp` on. The server takes its pages (each checked as a page,
  in order, all of them, else the package is refused) and, when `encoder`
  is its own (`magEncoderVersion`, counted up with any change to the
  packets), each packet that is a valid one as it is; the others it makes.
  Its title, issue and file name come from `npmag.json`.
- **The store** (`bsx/magazines/<id>/`, the id 16 hex digits):
  `meta.json` (title and issue, at most 28 characters each, taken from the
  file's name: in `Nintendo Power 028 (Sep 1991) Mario.cbr` the title is
  what comes before the brackets and the issue what is in them, `_` a
  space; the file's name; when it came; pages; pages made; an error;
  the marks; a revision counted up by each change; how many times its pages
  were made), `source` (until it is unpacked), `pages/` (the pictures,
  kept), `snes/` (a packet per page, `t-<mark>.npt` per mark with a text),
  `web/` (the admin page's pictures of the pages, made when first asked
  for). At most 200 magazines, newest first. A worker makes them
  one at a time in the background, in the order they came, two pages at
  once where there are three cores or more (a Raspberry Pi has four: the
  netplay traffic keeps its own); what was not finished when the server
  stopped is made on when it starts.
- **A page's packet** (`magPacket`, at most 480 KB: PSRAM banks `$81-$8F`):
  `NPMP`, the reading level's offset (u32), the overview (an NPI2 picture
  of at most 256 x 192, the whole page), zeros to a multiple of 32, then the
  reading level (NPS1, `bsx_scan_pic.go`): the page scaled to 800 pixels
  wide, one set of 7 palettes
  of 15 colours for the page, the paper made white, text without dithering
  and pictures with ordered dithering; 8 x 8 tiles kept once each, in the
  order they are first used from the top; its header (`NPS1`, page and
  pages, width and height in tiles, tiles, the offsets of the map, the
  palettes and the tiles), the palettes, the map (u16 tile ids, 0 is
  paper), each tile's palette (1-7, a byte) to a multiple of 32, the tiles
  (32 bytes, 4bpp) from a multiple of 32 so that none crosses a 32 KB bank.
  The level fits 14 banks (14336 tiles at most): a page over it is made
  narrower by the area it is over (up to 4 tries, not under 320 pixels;
  then "too much detail").
- **Made on a PC** (`netplay-server -make-magazine <files>`;
  `make-magazine.bat` next to `netplay-server.exe` gives it the files
  dragged onto it, many at once): each magazine (a collection: each in it)
  made with all the cores into `<its name>.npmag` next to its file; a
  package given is left as it is. The work files are in a hidden folder
  beside it, not synced to the disk one by one, and go after. It says each
  one's pages, size and time, and at the end how many were made and not
  (exit 1 when one was not), and that the files are uploaded on the admin
  page. Nintendo Power 028 (108 pages): 23 s with 12 threads (i7-8700K),
  2 min 9 s as a server makes it on one core.
- **Marks** (at most 120 a magazine): a region of a page (its place and size
  in fractions of the page) with a title (1 to 28 characters) and a text (at
  most 20000 characters), in page order and down the page. A mark's text
  for the SNES (`t-<mark>.npt`, written when a mark changes and when the
  server starts): `NPMT`, its lines (u16), the lines (28 characters each,
  wrapped as the viewer wraps, a blank line between paragraphs; at most 1000:
  the 1000th says "(The rest is cut here.)").
- **The channels:** a magazine's pages are fast channels (16.4), page 1 at
  the base and on, read from the disk when a MiSTer asks (`putFiles`; named
  by the magazine's id and how many times its pages were made, so a mark or a
  title changed takes no new channels); a mark's text has a channel of its
  own, named by the mark and its text (a text changed takes one new
  channel).
- **The town:** a building's list `magazines` (the admin page's Town:
  "Magazines") is the shelf: a line per magazine made whole, newest first
  (name: the title; text: title, issue, the number of pages and how to
  read it). `{magazines}` in a text is the newest ("No magazines on the
  shelf.").
- **The reader** (`reader.s` -> `bsx_reader.bin`, 32 KB LoROM, the
  program's first fragment `$80:8000-$BFFF` with its document at
  `$80:B000`, the second the header and vectors at `$80:FFB0`): the
  document `NPM1`, pages (u16), the first page's channel, marks (u16), 0,
  the title (28) and its line under it (28: the issue and the pages), then
  the marks (32 bytes each: page, its centre's x and y on the page in
  256ths, its text's channel (0: none), its title in 26). Each page is
  received on stream 2 into `$81:8000` on (the packet's first frame starts
  it, its last ends it, and its repeats after are left out; a page turned
  tunes the next channel and waits for its first frame). The top band has
  the title, the share received in percent while it comes, and the page
  ("2/108"); the bottom band the buttons for what is on the screen.
  - **The overview** shows when its part has come: the whole page, centred,
    with a red frame the size of the screen at the reading level. The
    direction keys move the frame (2 pixels a frame, faster when held, 8 at
    most), A reads there, L and R turn the page, Select opens the list, Y
    shows the text of the mark on the page nearest the frame's centre (when a
    mark there has one), B or Start go back to the town ("A:Read L/R:Page
    SEL:List").
  - **Reading** shows the reading level at the frame's place and scrolls
    smoothly with the direction keys (the same speeds) within the page; B
    goes back to the overview (the frame where reading was), L and R turn
    the page, Select the list, Y the text of the mark nearest the screen's
    centre ("Y:Text" on the band when a mark on the page has a text), Start
    the town. It keeps a window of 33 x 29 tiles on BG1's
    64 x 32 map: a column or a row comes in as it scrolls and one goes; a
    tile of the page has a place in VRAM (1023) while the window shows it
    (the same tile twice: one place), copied by the CPU from PSRAM to WRAM
    and by DMA into VRAM in the next vblank (a DMA from PSRAM fails on the
    MiSTer), at most 64 a frame. A place whose tile has not come shows
    paper and is looked at again, a row a frame, round after round until a
    whole round finds none missing. A frame's work that takes longer than a
    frame goes up whole in the next vblank with its scroll (the NMI takes it
    only when it is done).
  - **The list** (Select; the page goes on coming): the issue and pages, "Go
    to page n of m" (left and right by 1, L and R by 10), then the marks (the
    page and the title, 20 at a time, ^ and v when there are more). Up and
    down pick a line (held: again after 16 frames, then every 4), the line
    picked is a band. A goes: to the page's overview, or to the mark: its
    page, then reading with the screen centred on the mark's centre once
    that page's reading level is here. Y on a mark with a text shows it; B
    or Select go back to where they were.
  - **A mark's text** (Y): received on stream 1 (its channel) into WRAM
    `$7F:9000` and shown as it comes, 24 lines of 28 characters on the paper
    with the mark's title on the band ("The text is on its way." until
    then); up and down a line (held: on), L and R 22 lines; B goes back to
    the list or the page. Stream 1 goes at the broadcast's pace on the
    MiSTer (16.3: about 4 KB/s), the page on stream 2 goes on meanwhile.
- **The admin page** (section Magazines; the Help says where things are):
  - **Shelf:** each magazine with its pages, how far it is ("Waiting",
    "Unpacking", "Making page 34 of 108", "On the shelf", or its error in
    red) and when it came; the one being made with a bar, asked for every 2
    seconds (`GET /admin/magazines/status`), the page again when none is.
    Per magazine: title and issue, Try again (only after an error), Remove
    (with its files; not while it is being made). "Add a magazine": one or
    more files of up to 2 GB each, read as they come straight to the disk
    (the forms' 64 MB do not count: the page's token must come before the
    files in the request, else 403), with how far the upload is shown; the
    titles taken in are named (and the file that was not, with why); how to
    make them on a PC with `make-magazine.bat`; the inbox's path.
  - **Pages and marks** (magazines on the shelf): the magazine, the page
    (Previous, Next, its number), and the view: the scan, reading on the
    SNES (the reading level as the SNES draws it), the whole page on the
    SNES (the overview). The marks of the page are drawn on it (red, the one
    changed blue, with their titles); a drag makes a region, a mark picked
    (on the page or in the list beside it) is changed in the form (title,
    text) and a drag moves its region; Remove the mark. The page's pictures
    come from `GET /admin/magazines/page?id=&p=&v=scan|snes|over` (the scan
    at most 1200 pixels wide as JPEG, the others PNG), made once and kept in
    `web/`. The page keeps the magazine, page and view in the browser.
  - **Read the text** (when Tesseract is on the server, its languages to pick,
    `eng` first, `osd` and `equ` left out; otherwise the page says what to
    install): the mark's region of the scanned page, scaled so the page would
    be about 3000 pixels wide (1 to 4 times, at most 40 megapixels), grey,
    read by `tesseract <png> stdout -l <lang> --psm 3` (at most 2 minutes);
    its lines joined into paragraphs (a word broken with "-" before a small
    letter whole again, spaces single, a blank line between paragraphs) and
    put in place of the mark's text. Tesseract is found on the PATH or next
    to the server, looked for again after a minute.
- **Errors:** a file that is not a magazine, or a page that cannot be read
  or made, puts the error on the magazine (it stays off the shelf).


## 17. High scores (in progress, branches `highscores` (NES_MiSTer) and `satellaview` (SNES_MiSTer, Main_MiSTer, server); ROADMAP 6F, `research/highscores.md`)

A game's score goes from the core's RAM to the netplay server and into the
BS-X town, without changing the game: the core watches a few RAM addresses,
Main turns the bytes into the score with a description of the game, and the
server keeps the lists.

### 17.1 The score watch (normative, `rtl/score_watch.sv`, both cores)

- **8 slots**, each: on, an address, the last byte written there, and a count
  of writes (8 bits, wrapping). Writing a slot's configuration sets its value
  and count to 0.
- **NES** (`NES = 1`, 16-bit addresses): the CPU bus after DMA
  (`rtl/nes.v` `cpu_bus_addr/data/write` = `addr`, `dbus`, `mw_int`). An
  address below `$2000` matches every mirror of the internal RAM.
- **SNES** (17-bit WRAM offsets): the WRAM's own write strobe in `SNES.sv`
  (`~WRAM_CE_N & ~WRAM_WE_N & SNES_SYSCLKF_CE`, `WRAM_ADDR`, `WRAM_D`). The
  data comes straight from the SDRAM's read buffer during a DMA from ROM;
  `SNES.sdc` gives that one path two clocks, so a DMA write from ROM to a
  watched address may be seen with the bus's earlier byte. The games write
  their scores with the CPU.
- A write held for several cycles counts once; the value is the last byte of
  the write. The bus is registered one cycle before the compare (timing).
- **Passive:** the watch only listens; nothing in the emulated machine
  changes (netplay's lockstep is untouched).

### 17.2 Main's commands (`hps_ext`, EXT_BUS)

- **`SCORE_SET` (0x52):** word 1 `{on, 12'd0, slot[2:0]}`, word 2 address
  `[15:0]`, word 3 address `[16]` (SNES; the NES core takes the slot with word 2
  and ignores word 3). Main always sends three words.
- **`SCORE_GET` (0x53):** words 1-8 `{count, value}` of slots 0-7 (word n is
  read in the transfer with byte count n, as `BSX_GET`).
- The NES core gets its own `rtl/hps_ext.v` (only these two commands) on
  `hps_io`'s `EXT_BUS`; the SNES core's `hps_ext.v` gains them.

### 17.3 The description of a game (server `scores.go`, Main `score_logic.cpp`)

```
game=Kung Fu
core=NES
md5=<md5 of the whole game file>   (several lines for several versions)
addr=0x0531,0x0532,...             up to 8 slots in all, most significant first (le: least significant first)
format=digits                      digits (one per byte), bcd, le, be (le/be at most 7 bytes)
digitbase=0                        digits: the byte for digit 0
multiply=10                        the score is the value times this
max=9999990                        anything above is not sent, and refused
active=0x0040==0x01                optional: only while this byte has this value (one more slot)
```

Built into the server (our own, found in the simulations; not
RetroAchievements data), and files `*.ini` in `<data_dir>/scores/` (`bsx/scores/` on a server that had them there; 7, Features) (a file wins for
its md5s). Built in:

- **Kung Fu** (NES, `Kung Fu (Japan, USA) (En).nes`, md5 e53da2a7…):
  `$0530-$0536` digits, most significant first (the game's own add routine at
  `$CBA5` adds digit by digit; the screen shows `$0531-$0536`); active while
  `$0537 == 0` (`$0F` in the attract mode, where it mutes the APU).
- **Super Mario World** (SNES, `Super Mario World (U) [!].smc`, md5
  cdd3c8c3…): `$7E0F34-$0F36` little-endian, times 10 (12345 written there made
  the status bar show 123450 in `snes_sim`); active while the game mode
  `$7E0100 == $14` (in a level).

### 17.4 Main (`support/netplay/score.cpp`)

- **When:** a game loads in OSD slot 1 of a NES or SNES netplay core (one
  with the OSD option Netplay) and netplay.ini has `server=`. Main takes the
  file's md5 and asks `GET /scoredef?key=&md5=` on its own thread; 404 means
  the game has no description (nothing more happens).
- **The watch:** with a description, the main thread writes all 8 slots (the
  description's addresses on, the rest off) and reads `SCORE_GET` every 100 ms.
- **When a score is sent** (`ScoreTracker`): a change of the score starts a
  2 s wait. Games rewrite their score often with the same value (Kung Fu about
  every 15 frames), so a write alone does not: the counts only show that every
  score address has been written since the game loaded. When the score stayed
  the same for 2 s, is valid for the format, above 0, at most max and above
  the best sent for this game, and the active condition holds (until it does,
  the score waits), it is sent: `POST /score?key=` with `md5`, `name`
  (netplay.ini `name=`) and `score`. The thread does the request.
- **Stop:** a core change or another game stops the thread (its waits are cut
  into 200 ms steps) and forgets the description.

### 17.5 The server (`server/scores.go`)

- **`GET /scoredef?key=&md5=`:** the description text, 404 without one.
- **`POST /score?key=`:** only POST; at most one per second per address; an
  md5 with a description; the score 1..max; the name cleaned as in the lobby
  ("Someone" without one). The player's best per game is kept: a member's by
  their card (the place follows the card under any name, and shows the name
  they last played under; a place from before cards under the member's name
  is theirs), a guest's by name; the 10 best per
  game in `<data_dir>/scores.json` (or `bsx/scores.json`, as above; written as in 7, Storage). A new first place is the record.
- **In the town:** `{scores}` (the top 3 of each game, "Kung Fu: Alex 12300,
  Bo 9900."), `{record}` (the newest first place of the last 24 hours, "Alex
  beat the Kung Fu high score: 12300!", else "No new records today.").

### 17.6 Tests (high scores)

| Test | What | Pass |
| --- | --- | --- |
| T2h NES | `NES_MiSTer/sim/core` (the whole NES core in Verilator: T65 through GHDL, `nes_sim`): `--watch` on the game's score addresses, played with `--pad` | after every frame each slot equals the byte in the core's memory (the SDRAM, not the bus the watch listens to); changes seen (passed 2026-11-21, Kung Fu's 8 slots: 11963 checks, 6035 changes, 0 differences) |
| T2h SNES | `snes_sim` with the watch on WRAM | the same against WRAM (passed 2026-11-21: 7757 checks, 1844 changes, 0 differences) |
| T3h | `test_score` (`make -C Main_MiSTer/support/netplay/test`): the description (good and 8 broken), the formats, `ScoreTracker` (rewritten with the same value still settles, not twice, higher again, max, an add in progress, unwritten digits, active, already written at the first look); `NP_SCORE_REPLAY` plays a core's `--watch` log through it (Kung Fu from `nes_sim`: 300, 600, 900 sent); against the real server (`BSX_SERVER=`): the description for the md5, 404, a score lands as the record, above max refused, `scores.json` | all pass |
| Server (Go) | `scores_test.go`: descriptions (built in and folder), `/scoredef` (key, 404), `/score` (POST only, one per second, unknown md5, range, best per player, record, 10 kept, the name cleaned), `{scores}` and `{record}` in the broadcast, the record after 24 h | all pass |
| T4h | Quartus NES and SNES with the watch | timing met |
| T5h | Kung Fu and Super Mario World on the MiSTer with a server | the score on the screen is the server's (Kung Fu passed 2026-11-21: 300 to 20590 sent, 20590 on the screen) |
