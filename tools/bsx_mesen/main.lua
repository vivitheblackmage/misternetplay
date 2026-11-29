-- main.lua: loads walk.lua and drive.lua from BSXM_DIR (run.sh sets it)
local d = os.getenv("BSXM_DIR") .. "/"
dofile(d .. "walk.lua")
dofile(d .. "drive.lua")
-- EXTRA=<a Lua file>: one more script (a debugging watch)
if os.getenv("EXTRA") then dofile(os.getenv("EXTRA")) end
