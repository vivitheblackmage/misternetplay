-- prog.lua: one of our BS-X programs run straight as a ROM (no BIOS, no
-- receiver), with a live packet written where the program receives it, as
-- if stream 2 had brought it: PKT=file (the packet), PKTAT="F F ..." (the
-- frames), LBUF (WRAM offset of the buffer, default 0x8000), BUFCH (the WRAM
-- offset of the buffer's channel word, default 0x26), LCH (the channel).
-- With drive.lua's PRESS, SHOTS, END, OUT.
local d = os.getenv("BSXM_DIR") or "./"
dofile(d .. "drive.lua")
-- PKT2 at PKT2AT: a second packet (what changed); PKTS a series
local function rd(name) local f = io.open(name, "rb"); local s = f:read("a"); f:close(); return s end
local at = {}
if os.getenv("PKT") then
  for x in string.gmatch(os.getenv("PKTAT") or "60", "%d+") do at[tonumber(x)] = rd(os.getenv("PKT")) end
end
if os.getenv("PKT2") then
  for x in string.gmatch(os.getenv("PKT2AT") or "", "%d+") do at[tonumber(x)] = rd(os.getenv("PKT2")) end
end
-- PKTS="file@frame,file@frame,...": a series of packets
for f, x in string.gmatch(os.getenv("PKTS") or "", "([^,@]+)@(%d+)") do at[tonumber(x)] = rd(f) end
local lbuf = tonumber(os.getenv("LBUF") or "32768")
local bufch = tonumber(os.getenv("BUFCH") or "38")
local lch = tonumber(os.getenv("LCH") or "16195")
-- QUIET=offset: the program's receiving channel word (WRAM) kept 0, so it
-- does not read the missing receiver's open bus over the packets
local quiet = tonumber(os.getenv("QUIET") or "")
-- PARTS=dir: fast channels' files (part_XXXX.bin, XXXX the channel in
-- hex): when the program tunes one (RXCH: the WRAM offset of its receiving
-- channel word, its buffer's number the word after; BUFCH0: the first
-- buffer's channel word), the file goes into that buffer whole at once, as
-- if stream 2 had brought it, and the channel is done
local parts = os.getenv("PARTS")
local rxchoff = tonumber(os.getenv("RXCH") or "28")
local bufch0 = tonumber(os.getenv("BUFCH0") or "42")
local bufs = {[0] = 0x10000, [1] = 0x18000, [2] = 0x8000, [3] = 0x10000}
local wram = emu.memType.snesWorkRam
-- PARTDELAY=frames: a part comes that long after it is tuned, as on the
-- MiSTer (a connection and the stream for each part); 0 at once
local pdelay = tonumber(os.getenv("PARTDELAY") or "0")
local n = 0
local pend = nil -- the part asked for: its channel, its buffer, the frame
local function deliver()
  local ch = emu.read(rxchoff, wram) | (emu.read(rxchoff + 1, wram) << 8)
  if ch ~= 0 then
    local f = io.open(string.format("%s/part_%04x.bin", parts, ch), "rb")
    if f then
      f:close()
      pend = {ch, emu.read(rxchoff + 2, wram), n}
      emu.write(rxchoff, 0, wram)
      emu.write(rxchoff + 1, 0, wram)
    end
  end
  if pend == nil or n - pend[3] < pdelay then return end
  local f = io.open(string.format("%s/part_%04x.bin", parts, pend[1]), "rb")
  local s = f:read("a"); f:close()
  local b = pend[2]
  for i = 1, #s do emu.write(bufs[b] + i - 1, string.byte(s, i), wram) end
  emu.write(bufch0 + b * 2, pend[1] & 0xFF, wram)
  emu.write(bufch0 + b * 2 + 1, pend[1] >> 8, wram)
  pend = nil
end
emu.addEventCallback(function()
  n = n + 1
  if parts then deliver() end
  if quiet then
    emu.write(quiet, 0, emu.memType.snesWorkRam)
    emu.write(quiet + 1, 0, emu.memType.snesWorkRam)
  end
  local pkt = at[n]
  if pkt then
    for i = 1, #pkt do emu.write(lbuf + i - 1, string.byte(pkt, i), emu.memType.snesWorkRam) end
    emu.write(bufch, lch & 0xFF, emu.memType.snesWorkRam)
    emu.write(bufch + 1, lch >> 8, emu.memType.snesWorkRam)
  end
end, emu.eventType.startFrame)
