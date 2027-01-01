-- Fake mission to test tools/airfields/survey.lua outside DCS: one airfield, a ship, and an
-- airfield that DCS cannot measure.
env = { info = function(s) print("INFO SCRIPTING: " .. s) end, mission = { theatre = "Syria" } }
coord = { LOtoLL = function(p) return 35 + p.x / 110941, 36 + p.z / 91290, 0 end }
Airbase = { Category = { AIRDROME = 0, HELIPAD = 1, SHIP = 2 } }
local function stand(x, z, kind) return { vTerminalPos = { x = x, y = 300, z = z }, Term_Type = kind or 104 } end
local function base(name, category, more)
  local b = { getID = function() return 7 end, getName = function() return name end, getPoint = function() return { x = 0, y = 300, z = 0 } end,
    getDesc = function() return { category = category } end, getRunways = function() return {} end, getParking = function() return {} end }
  for k, v in pairs(more or {}) do b[k] = v end
  return b
end
world = { getAirbases = function() return {
  base("Hama", 0, {
    getRunways = function() return { { course = -math.pi / 2, Name = 9, position = { x = 0, y = 300, z = 0 }, length = 2000, width = 45 } } end,
    getParking = function() return { stand(0, 900, 16), stand(0, 905, 16), stand(0, 910, 16), stand(0, 915, 16), stand(0, -905, 40), stand(0, -910, 40), stand(0, -915, 40), stand(0, -920, 40), stand(-3000, 0), stand(540, 0), stand(560, 20), stand(560, -20) } end }),
  base("Stennis", 2),
  base("Silent", 0, { getID = function() return 9 end, getRunways = function() return nil end }),
  base("Broken", 0, { getID = function() return 8 end, getPoint = function() error("no position") end }),
} end }
dofile(arg[1])
