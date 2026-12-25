-- Faux jeu pour essayer OgmaHook.lua hors de DCS.
local out, dir = arg[1], arg[2]
local function widget()
  local w = { vis = true, skin = { skinData = { states = { released = { { text = {} } } } } } }
  function w:getSkin() return self.skin end function w:setSkin(s) assert(s) self.skin = s end
  function w:setVisible(v) self.vis = v end function w:setText(t) self.text = t end
  function w:setBounds(x, y, a, b) assert(x and y and a and b) self.b = { x, y, a, b } end
  function w:setSize(a, b) self.size = { a, b } end function w:setHasCursor() end
  return w
end
local win
package.preload.dxgui = function() return { GetScreenSize = function() return 1920, 1080 end } end
package.preload.Skin = function() return { windowSkinChatMin = function() return widget().skin end } end
package.preload.lfs = function() return { writedir = function() return "" end } end
package.preload.DialogLoader = function() return { spawnDialogFromFile = function()
  dofile(dir .. "/OgmaSubtitles.dlg") win = widget()
  for k in pairs(dialog.children) do win[k] = widget() end
  return win end } end
local cb, log = nil, {}
DCS = { setUserCallbacks = function(h) cb = h end, isServer = function() return false end, getModelTime = function() return 100 end,
  getCurrentMission = function() return { mission = { weather = { atmosphere_type = 0, qnh = 760, season = { temperature = 12 },
    wind = { atGround = { speed = 4.1, dir = 90 } }, visibility = { distance = 80000 }, enable_fog = false,
    fog2 = { mode = 4, manual = { { time = 0, visibility = 800, thickness = 200 }, { time = 3600, visibility = 6000, thickness = 100 } } },
    clouds = { base = 762, density = 0, thickness = 200, iprecptns = 0, preset = "Preset13" } } } } end }
net = { log = function(s) log[#log + 1] = s end, get_my_player_id = function() return 3 end, get_name = function() return "Bob" end,
  recv_chat = function(t, f) log[#log + 1] = "chat " .. t end }
dofile(dir .. "/OgmaHook.lua")
local socket = require("socket")
cb.onSimulationFrame()
cb.onChatMessage("bonjour", 3) cb.onChatMessage("atc request taxi", 4)
cb.onChatMessage('ATC, request "taxi"', 3)
local f, t0 = io.open(out, "w"), socket.gettime()
local seen = ""
while socket.gettime() - t0 < 2.5 do
  cb.onSimulationFrame()
  local s = ""
  for i = 1, 6 do local r = win["Line" .. i] if r.vis and r.text then s = s .. r.text .. "|" end end
  if s ~= seen then f:write(s, "\n") seen = s end
  socket.sleep(0.02)
end
f:write(table.concat(log, "\n")) f:close()
