-- Faux jeu pour essayer OgmaHook.lua hors de DCS.
local out, dir = arg[1], arg[2]
local real, load = dofile, loadfile
function loadfile(f) return load(dir .. "/" .. f:match("[^\\/]+$")) end
function dofile(f) return real(dir .. "/" .. f:match("[^\\/]+$")) end
local function widget()
  local w = { vis = true, skin = { skinData = { states = { released = { { text = {} } } } } } }
  function w:getSkin() return self.skin end function w:setSkin(s) assert(s) self.skin = s end
  function w:setVisible(v) self.vis = v end function w:setText(t) self.text = t end
  function w:setBounds(x, y, a, b) assert(x and y and a and b) self.b = { x, y, a, b } end
  function w:setSize(a, b) self.size = { a, b } if self.b then self.b[3], self.b[4] = a, b end end
  function w:setHasCursor(v) self.cursor = v end
  function w:getSize() return self.b and self.b[3] or 0, self.b and self.b[4] or 0 end
  function w:getPosition() return self.b[1], self.b[2] end
  function w:setPosition(x, y) self.b[1], self.b[2] = x, y if self.moved then self.moved(self) end end
  function w:addPositionCallback(f) self.moved = f end
  function w:addMouseUpCallback(f) self.click = f end
  function w:addHotKeyCallback(k, f) self.keys = self.keys or {} self.keys[k] = f end
  return w
end
local win, pan
package.preload.dxgui = function() return { GetScreenSize = function() return 1920, 1080 end } end
package.preload.Skin = function() return { windowSkinChatMin = function() return widget().skin end } end
package.preload.lfs = function() return { writedir = function() return "" end } end
package.preload.DialogLoader = function() return { spawnDialogFromFile = function(f)
  f = f:match("[^\\]+$")
  real(dir .. "/" .. f) local d = widget() d.b = { 0, 0, 0, 0 }
  for k in pairs(dialog.children) do d[k] = widget() end
  if f == "OgmaPanel.dlg" then pan = d else win = d end
  return d end } end
local cb, log = nil, {}
local function hornet(id, skill, second)
  return { type = "FA-18C_hornet", skill = skill, unitId = id, Radio = { { channels = { 305, 264, 265, 256, 254 }, modulations = { [1] = 0, [3] = 1 } }, { channels = { 305, second } } } }
end
local COALITION = { blue = { country = { { plane = { group = {
  { frequency = 305, units = { hornet(7, "Client", 264), hornet(8, "Client", 250) } }, { frequency = 251, task = "AWACS", units = { { type = "E-3A", skill = "High", unitId = 9, callsign = { 1, 1, 1, name = "Overlord11" } } } } } },
  helicopter = { group = { { frequency = 127.5, units = { { type = "UH-1H", skill = "Client", unitId = 12, Radio = { { channels = { 251, 264 } } } }, { type = "Ka-50", skill = "Client", unitId = 13 } } } } },
  ship = { group = { { units = { { type = "Stennis", skill = "High", frequency = 127500000, unitId = 20 } } } } } } } } }
local ZONES = { zones = {
  { name = "NOFLY Bravo", x = 1000, y = 2000, radius = 9260, type = 0 }, { name = "musique 1", x = 0, y = 0, radius = 15240, type = 0 },
  { name = "Bombing Range", x = 0, y = 0, radius = 3000, type = 2, verticies = { { x = 0, y = 0 }, { x = 1000, y = 0 }, { x = 1000, y = 1000 }, { x = 0, y = 1000 } } } } }
local DRAWN = { layers = {
  { name = "Red", objects = { { name = "No fly rouge", visible = true, primitiveType = "Polygon", polygonMode = "circle", mapX = 0, mapY = 0, radius = 500 } } },
  { name = "Blue", objects = { { name = "Restricted area", visible = true, primitiveType = "Polygon", polygonMode = "rect", mapX = 10000, mapY = 20000, width = 4000, height = 2000, angle = 90 },
    { name = "NFZ texte", visible = true, primitiveType = "TextBox", mapX = 0, mapY = 0 } } },
  { name = "Common", objects = { { name = "Interdit", visible = true, primitiveType = "Line", closed = true, mapX = 5000, mapY = 0, points = { { x = 0, y = 0 }, { x = 0, y = 900 }, { x = 900, y = 0 } } } } } } }
DCS = { setUserCallbacks = function(h) cb = h end, isServer = function() return false end, getModelTime = function() return 100 end,
  getCurrentMission = function() return { mission = { theatre = "Caucasus", coalition = COALITION, triggers = ZONES, drawings = DRAWN, weather = { atmosphere_type = 0, qnh = 760, season = { temperature = 12 },
    wind = { atGround = { speed = 4.1, dir = 90 } }, visibility = { distance = 80000 }, enable_fog = false,
    fog2 = { mode = 4, manual = { { time = 0, visibility = 800, thickness = 200 }, { time = 3600, visibility = 6000, thickness = 100 } } },
    clouds = { base = 762, density = 0, thickness = 200, iprecptns = 0, preset = "Preset13" } } } } end }
net = { log = function(s) log[#log + 1] = s end, get_my_player_id = function() return 3 end,
  get_player_info = function(id, k) return k == "slot" and ({ [3] = "8_2", [4] = "8", [5] = "7", [6] = "81" })[id] end, get_player_list = function() return { 3, 4, 5, 6 } end, get_name = function() return "Bob" end,
  recv_chat = function(t, f) log[#log + 1] = "chat " .. t end }
DCS.isMultiplayer = function() return true end
Export = { LoLoCoordinatesToGeoCoordinates = function(x, z) return { latitude = 42 + x / 111000, longitude = 41 + z / 83000 } end, LoIsOwnshipExportAllowed = function() return true end, LoIsObjectExportAllowed = function() return false end }
dofile("OgmaHook.lua")
local socket = require("socket")
cb.onSimulationFrame()
cb.onChatMessage("bonjour", 3) cb.onChatMessage("atc request taxi", 4)
cb.onChatMessage('ATC, request "taxi"', 3)
local f, t0 = io.open(out, "w"), socket.gettime()
local seen, step = ""
while socket.gettime() - t0 < 2.5 do
  cb.onSimulationFrame()
  local s = ""
  for i = 1, 6 do local r = win["Line" .. i] if r.vis and r.text then s = s .. r.text .. "|" end end
  if s ~= seen then f:write(s, "\n") seen = s end
  -- Le joueur ouvre la fenêtre, la déplace, clique, puis la ferme.
  if pan and pan.keys then
    step = (step or 0) + 1
    if step == 3 then pan.keys["Ctrl+Shift+o"]() end
    if step == 6 then
      f:write("FENETRE ", pan.b[1], " ", pan.b[3], " ", tostring(pan.cursor), "\n")
      for i = 1, 16 do local r = pan["Row" .. i] if r.vis then f:write("R ", r.text, "\n") end end
      for i = 1, 8 do local r = pan["Button" .. i] if r.vis then f:write("B ", r.text, " ", table.concat(r.b, " "), "\n") end end
      pan:setPosition(5000, -40)
      for i = 1, 8 do local r = pan["Button" .. i] if r.vis and r.text:find("Say altimeter") then r.click() end end
    end
    if step == 9 then pan.keys["Ctrl+Shift+o"]() f:write("FERMEE ", pan.b[3], " ", tostring(pan.cursor), " ", tostring(pan.Row1.vis), "\n") end
  end
  socket.sleep(0.02)
end
f:write(table.concat(log, "\n")) f:close()
