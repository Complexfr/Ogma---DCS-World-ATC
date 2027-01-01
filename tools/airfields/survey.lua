-- Measures the airfields of a DCS map: runways, parking, altitude. For the person who updates
-- assets/airfields.json, never for the players: Ogma does not install it.
--
-- In the mission editor: any mission on the map, a trigger "MISSION START", the action
-- "DO SCRIPT FILE" with this file, then fly the mission for a few seconds. The result is in
-- Saved Games/DCS/Logs/dcs.log: go run ./tools/airfields survey <that file>
--
-- It only reads the map and writes to the log. It changes nothing in the mission.

local function out(...) env.info("OGMA-SURVEY|" .. table.concat({ ... }, "|")) end

local function place(x, z)
  local lat, lon = coord.LOtoLL({ x = x, y = 0, z = z })
  return string.format("%.6f|%.6f", lat, lon)
end

-- Stands where no plane parks: on a runway, or for helicopters only.
local aside = { [16] = true, [40] = true }

-- The stand with the most neighbours: the middle of the main apron.
local function apron(stands)
  local best, most = nil, -1
  for _, a in ipairs(stands) do
    local p, n = a.vTerminalPos, 0
    for _, b in ipairs(stands) do
      local q = b.vTerminalPos
      if not aside[b.Term_Type] and (p.x - q.x) ^ 2 + (p.z - q.z) ^ 2 < 300 ^ 2 then n = n + 1 end
    end
    if not aside[a.Term_Type] and n > most then best, most = p, n end
  end
  return best
end

local function measure(base)
  local id, p = base:getID(), base:getPoint()
  out("field", id, base:getName(), place(p.x, p.z), string.format("%.1f", p.y))
  local runways = base:getRunways()
  if not runways then error("DCS does not give its runways") end
  for _, r in ipairs(runways) do
    -- The course is in radians, with the sign of mathematics: x points north, z east.
    local c, half = -r.course, r.length / 2
    local dx, dz = math.cos(c) * half, math.sin(c) * half
    out("runway", id, tostring(r.Name), place(r.position.x - dx, r.position.z - dz), place(r.position.x + dx, r.position.z + dz))
  end
  local k = apron(base:getParking() or {})
  if k then out("parking", id, place(k.x, k.z)) end
end

out("map", env.mission.theatre)
for _, base in ipairs(world.getAirbases()) do
  if base:getDesc().category == Airbase.Category.AIRDROME then
    local ok, why = pcall(measure, base)
    if not ok then out("error", base:getID(), base:getName(), tostring(why)) end
  end
end
out("end")
