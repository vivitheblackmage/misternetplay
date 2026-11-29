-- drive.lua: pad input and screenshots for a headless Mesen run.
--   PRESS="F:btn F-G:btn+btn ..."  (1 frame, or held F..G; buttons a b x y l r up down left right start select)
--   MASH="F-G/N:btn+btn"            (pressed one frame every N frames in F..G)
--   SHOTS="F F ..." or SHOTEVERY=N, END=F, OUT=prefix
--   LOAD=file (savestate at start), SAVE=F:file
local n = 0
local out = os.getenv("OUT") or "shot"
local held = {}
local function addbtns(f, g, s)
  for b in string.gmatch(s, "%a+") do
    for i = f, g do held[i] = held[i] or {}; held[i][b] = true end
  end
end
for f, g, s in string.gmatch(os.getenv("PRESS") or "", "(%d+)%-?(%d*):([%a%+]+)") do
  f = tonumber(f); g = tonumber(g) or f; addbtns(f, g, s)
end
for f, g, k, s in string.gmatch(os.getenv("MASH") or "", "(%d+)%-(%d+)/(%d+):([%a%+]+)") do
  for i = tonumber(f), tonumber(g), tonumber(k) do addbtns(i, i, s) end
end
local shots = {}
for f in string.gmatch(os.getenv("SHOTS") or "", "%d+") do shots[tonumber(f)] = true end
local every = tonumber(os.getenv("SHOTEVERY") or "0")
local stop = tonumber(os.getenv("END") or "600")
local savef, savefile = string.match(os.getenv("SAVE") or "", "(%d+):(.+)")
savef = tonumber(savef)
local load = os.getenv("LOAD")
local dumpdp = tonumber(os.getenv("DUMPDP") or "")
local loaded = false
emu.addEventCallback(function()
  if load and not loaded then
    local f = io.open(load, "rb"); local st = f:read("a"); f:close()
    emu.loadSavestate(st); loaded = true
  end
end, emu.eventType.startFrame)
emu.addEventCallback(function()
  if held[n] then emu.setInput(held[n], 0) end
end, emu.eventType.inputPolled)
emu.addEventCallback(function()
  n = n + 1
  if shots[n] or (every > 0 and n % every == 0) then
    local f = io.open(string.format("%s_%05d.png", out, n), "wb"); f:write(emu.takeScreenshot()); f:close()
    if dumpdp then
      -- WRAM's first bytes (a program's direct page), for debugging
      local t = {}
      for a = 0, dumpdp - 1 do t[#t + 1] = string.format("%02X", emu.read(a, emu.memType.snesWorkRam, false)) end
      local st = emu.getState()
      local c = {}
      local pc = (st["cpu.k"] or 0) * 65536 + (st["cpu.pc"] or 0)
      for a = pc - 8, pc + 8 do c[#c + 1] = string.format("%02X", emu.read(a, emu.memType.snesMemory, false)) end
      print("code at pc-8: " .. table.concat(c, " "))
      print(string.format("frame %d pc %02X:%04X dp: %s", n, st["cpu.k"] or 0, st["cpu.pc"] or 0, table.concat(t, " ")))
    end
  end
  if savef and n == savef then
    local f = io.open(savefile, "wb"); f:write(emu.createSavestate()); f:close()
  end
  if n >= stop then emu.stop(0) end
end, emu.eventType.endFrame)
