-- Ogma: sends your position, and those the server allows, to the Ogma application
-- over UDP on this PC only (127.0.0.1). Controls nothing in DCS.
local host, port = "127.0.0.1", 47811

package.path = package.path .. ";.\\LuaSocket\\?.lua"
package.cpath = package.cpath .. ";.\\LuaSocket\\?.dll"
local ok, socket = pcall(require, "socket")
if not ok then return end
local udp = socket.udp()
udp:settimeout(0)
OGMA = OGMA or {}
local reload = OGMA.reload
OGMA.reload = nil

local function num(v) return type(v) == "number" and v == v and v or 0 end
local function str(s)
  s = tostring(s or ""):gsub('[%c"\\]', " ")
  return '"' .. s:sub(1, 60) .. '"'
end
local function call(f, ...)
  if type(f) ~= "function" then return nil end
  local good, a = pcall(f, ...)
  if good then return a end
end
local function allowed(f)
  if type(f) ~= "function" then return true end
  return call(f) and true or false
end
local function send(s) udp:sendto(s, host, port) end

-- Cockpit radios, read only: device, frequency in Hz, power.
-- Simplified aircraft (FC3) have none: nothing is sent then.
local plane, ids, scanned = nil, {}, -100
local function radio(i)
  local d = call(GetDevice, i)
  if d == nil or d == 0 then return nil end
  local good, f, on = pcall(function()
    if type(d.get_frequency) ~= "function" then return nil end
    return d:get_frequency(), d:is_on()
  end)
  if good and type(f) == "number" and f == f then return f, on and 1 or 0 end
end
local function radios()
  if type(GetDevice) ~= "function" then return "" end
  local id, now = tostring(call(LoGetPlayerPlaneId)), os.clock()
  if id ~= plane or now - scanned > 15 or now < scanned then
    plane, scanned, ids = id, now, {}
    for i = 1, 120 do
      if radio(i) then ids[#ids + 1] = i end
    end
  end
  local part = {}
  for _, i in ipairs(ids) do
    local f, on = radio(i)
    if f and f > 1e6 and f < 1e9 then part[#part + 1] = string.format("[%d,%.0f,%d]", i, f, on) end
  end
  if #part == 0 then return ',"rn":' .. #ids end
  return ',"r":[' .. table.concat(part, ",") .. "]"
end

-- What the server allows, according to DCS itself.
local function rights()
  local part = {}
  for k, f in pairs({ own = LoIsOwnshipExportAllowed or false, obj = LoIsObjectExportAllowed or false }) do
    if type(f) == "function" then part[#part + 1] = '"' .. k .. '":' .. tostring(allowed(f)) end
  end
  if #part > 0 then send('{"k":"e",' .. table.concat(part, ",") .. "}") end
end

local function own()
  local d = allowed(LoIsOwnshipExportAllowed) and call(LoGetSelfData)
  local p = d and (d.LatLongAlt or d.Position)
  if not p or not p.Lat then
    send('{"k":"s","own":false}')
    return
  end
  local w = call(LoGetVectorWindVelocity)
  local wind = ""
  if type(w) == "table" then wind = string.format(',"wn":%.2f,"we":%.2f', num(w.x), num(w.z)) end
  -- Gear position: the tower can warn about gear up on final.
  local m, gear = call(LoGetMechInfo), ""
  local g = type(m) == "table" and type(m.gear) == "table" and m.gear.value
  if type(g) == "number" and g == g then gear = string.format(',"gear":%.2f', g) end
  -- Bank: rocking the wings signals an aircraft without radio.
  if type(d.Bank) == "number" and d.Bank == d.Bank then gear = gear .. string.format(',"bank":%.0f', math.deg(d.Bank)) end
  -- Helicopter, for a type that Ogma does not know (Scripts/Database/wsTypes.lua: 1, 2).
  if type(d.Type) == "table" and d.Type.level1 == 1 and d.Type.level2 == 2 then gear = gear .. ',"heli":true' end
  send(string.format('{"k":"o","id":%s,"type":%s,"pilot":%s,"lat":%.7f,"lon":%.7f,"alt":%.1f,"agl":%.1f,"mmhg":%.2f,"side":%s,"tod":%.0f,"v":9%s%s%s}',
    str(call(LoGetPlayerPlaneId)), str(d.Name), str(call(LoGetPilotName)), num(p.Lat), num(p.Long), num(p.Alt),
    num(call(LoGetAltitudeAboveGroundLevel)), num(call(LoGetBasicAtmospherePressure)), str(d.Coalition),
    num(call(LoGetMissionStartTime)) + num(call(LoGetModelTime)), wind, gear, call(radios) or ""))
end

local function world()
  local list = allowed(LoIsObjectExportAllowed) and call(LoGetWorldObjects)
  if type(list) ~= "table" then
    send('{"k":"w","ok":false,"l":[]}')
    return
  end
  local me, part, n, land = tostring(call(LoGetPlayerPlaneId)), {}, 0, 0
  local self = call(LoGetSelfData)
  local at = type(self) == "table" and self.LatLongAlt
  local function flush()
    send('{"k":"w","ok":true,"l":[' .. table.concat(part, ",") .. "]}")
    part = {}
  end
  for id, o in pairs(list) do
    local p, t = o.LatLongAlt, o.Type
    -- level1 = 1: aircraft (airplanes and helicopters); 2: vehicles within
    -- 60 miles; 3: ships
    local k = p and type(t) == "table" and t.level1
    -- level2 = 16: air defence, useful from farther away than other vehicles
    local far = k == 2 and t.level2 == 16 and at and land < 220 and math.abs(num(p.Lat) - num(at.Lat)) < 2.5
      and math.abs(num(p.Long) - num(at.Long)) * math.cos(math.rad(num(at.Lat))) < 2.5
    if k == 2 and not far and (land >= 150 or not at or math.abs(num(p.Lat) - num(at.Lat)) > 1
      or math.abs(num(p.Long) - num(at.Long)) * math.cos(math.rad(num(at.Lat))) > 1) then k = nil end
    if k == 2 then land = land + 1 elseif k == 1 or k == 3 then n = n + 1 end
    if (k == 2 or (k == 1 or k == 3) and n <= 200) and tostring(id) ~= me then
      part[#part + 1] = string.format('[%s,%s,%s,%.6f,%.6f,%.1f,%s,%d,%.1f,%d]', str(id), str(o.Name), str(o.UnitName), num(p.Lat), num(p.Long), num(p.Alt),
        str(o.Coalition), t.level1, math.deg(num(o.Heading)), num(t.level2))
      if #part >= 40 then flush() end
    end
  end
  flush()
end

-- Bombs, rockets and missiles in flight, with the ground altitude under each: they
-- give the impact distance at the range. Shells are left out.
local falling = false
local function targets()
  local list = call(LoGetWorldObjects)
  if type(list) ~= "table" then return end
  local self, part = call(LoGetSelfData), {}
  local at = type(self) == "table" and self.LatLongAlt
  for id, o in pairs(list) do
    local p, t = o.LatLongAlt, o.Type
    local k = p and type(t) == "table" and t.level1
    if at and (k == 2 or k == 5 or type(o.Flags) == "table" and o.Flags.Static) and math.abs(num(p.Lat) - num(at.Lat)) < 0.3
      and math.abs(num(p.Long) - num(at.Long)) * math.cos(math.rad(num(at.Lat))) < 0.3 and #part < 300 then
      part[#part + 1] = string.format('[%s,%s,"",%.6f,%.6f,0]', str(id), str(o.Name), num(p.Lat), num(p.Long))
    end
  end
  send('{"k":"g","l":[' .. table.concat(part, ",") .. "]}")
end
local function shots()
  local list = allowed(LoIsObjectExportAllowed) and call(LoGetWorldObjects, "ballistic")
  local part, seen = {}, 0
  if type(list) == "table" then
    for id, o in pairs(list) do
      seen = seen + 1
      if seen > 600 or #part >= 40 then break end
      local p, t = o.LatLongAlt, o.Type
      if p and type(t) == "table" and t.level1 == 4 and t.level2 ~= 6 then
        local at = o.Position
        local h = type(at) == "table" and call(LoGetAltitude, at.x, at.z)
        part[#part + 1] = string.format('[%s,%s,%.7f,%.7f,%.1f,%.1f,%d]', str(id), str(o.Name), num(p.Lat), num(p.Long), num(p.Alt), num(h), num(t.level2))
      end
    end
  end
  if #part == 0 and not falling then return end
  if #part > 0 and not falling then targets() end
  falling = #part > 0
  send('{"k":"b","l":[' .. table.concat(part, ",") .. "]}")
end

-- When Ogma updates this file, it reloads without restarting the mission.
local good, lfs = pcall(require, "lfs")
local path = good and lfs.writedir and lfs.writedir() .. [[Scripts\Ogma\OgmaExport.lua]]
local function stamp() return path and lfs.attributes(path, "modification") end
local loaded, tried = call(stamp), nil
local function refresh()
  local t = call(stamp)
  if not t or t == loaded or t == tried then return end
  tried = t
  local f = loadfile(path)
  if not f then return end
  local old = OGMA.frame
  OGMA.reload = true
  if pcall(f) and OGMA.frame ~= old then pcall(udp.close, udp) else OGMA.frame = old end
  OGMA.reload = nil
end

local tOwn, tWorld, tShot, tRight, tFile = -1, -1, -1, -10, os.clock()
OGMA.frame = function()
  local now = os.clock()
  if now - tOwn >= 0.5 or now < tOwn then tOwn = now; pcall(own) end
  if now - tWorld >= 1 or now < tWorld then tWorld = now; pcall(world) end
  if now - tShot >= 0.1 or now < tShot then tShot = now; pcall(shots) end
  if now - tRight >= 3 or now < tRight then tRight = now; pcall(rights) end
  if now - tFile >= 3 or now < tFile then tFile = now; pcall(refresh) end
end
if not reload then
  local before = LuaExportAfterNextFrame
  LuaExportAfterNextFrame = function()
    if before then before() end
    OGMA.frame()
  end
end
