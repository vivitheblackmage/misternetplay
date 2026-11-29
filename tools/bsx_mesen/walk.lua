-- walk.lua: after drive.lua's input, walk to points: WALK="F:x,y;x,y;..." from
-- frame F once the player stands on the town's start (112,160), then press the buttons in AFTER ("btn btn ...", 30 frames apart).
-- Logs the player (WRAM $010F X, $0111 Y) every LOGEVERY frames.
local n = 0
local f0, pts = string.match(os.getenv("WALK") or "", "(%d+):(.*)")
f0 = tonumber(f0)
local path = {}
if pts then for x, y in string.gmatch(pts, "(%d+),(%d+)") do path[#path + 1] = {tonumber(x), tonumber(y)} end end
local after = {}
for b in string.gmatch(os.getenv("AFTER") or "", "%a+") do after[#after + 1] = b end
local i, done_at, stuck, last = 1, nil, 0, nil
local logevery = tonumber(os.getenv("LOGEVERY") or "0")
local function pos()
  local function w(a) return emu.read(a, emu.memType.snesWorkRam, false) + 256 * emu.read(a + 1, emu.memType.snesWorkRam, false) end
  return w(0x010F), w(0x0111)
end
local started = false
emu.addEventCallback(function()
  if not f0 or n < f0 then return end
  if not started then
    -- wait for the town: the player on the start (112,160) in front of Home
    local x, y = pos()
    if x ~= 112 or y ~= 160 then return end
    started = true
    print(string.format("frame %d: in the town", n))
  end
  if i <= #path then
    local x, y = pos()
    local t = path[i]
    local inp = {}
    if x < t[1] - 1 then inp.right = true elseif x > t[1] + 1 then inp.left = true end
    if y < t[2] - 1 then inp.down = true elseif y > t[2] + 1 then inp.up = true end
    if next(inp) == nil then i = i + 1; stuck = 0 else
      local key = x .. "," .. y
      if key == last then stuck = stuck + 1 else stuck = 0 end
      last = key
      if stuck > 60 then print(string.format("frame %d: stuck at %d,%d going to %d,%d", n, x, y, t[1], t[2])); i = i + 1; stuck = 0 end
      emu.setInput(inp, 0)
    end
    if i > #path then done_at = n; print(string.format("frame %d: at %d,%d", n, pos())) end
  elseif done_at then
    local k = math.floor((n - done_at) / 30) + 1
    if (n - done_at) % 30 == 5 and after[k] then local inp = {}; inp[after[k]] = true; emu.setInput(inp, 0); print(string.format("frame %d: %s", n, after[k])) end
  end
end, emu.eventType.inputPolled)
emu.addEventCallback(function()
  n = n + 1
  if logevery > 0 and n % logevery == 0 then
    local st = emu.getState()
    local x, y = pos()
    print(string.format("frame %d: player %d,%d scroll %d,%d", n, x, y, st["ppu.layers[0].hscroll"], st["ppu.layers[0].vscroll"]))
  end
end, emu.eventType.endFrame)
