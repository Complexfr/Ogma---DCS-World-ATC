-- Ogma : affiche dans DCS les sous-titres de l'ATC et transmet à Ogma les
-- messages du chat qui commencent par « atc ». Échange en UDP sur ce PC
-- seulement (127.0.0.1). Ne modifie rien dans le jeu ni dans la mission.
local function load()
  package.path = package.path .. ";.\\LuaSocket\\?.lua;.\\Scripts\\?.lua;.\\Scripts\\UI\\?.lua"
  package.cpath = package.cpath .. ";.\\LuaSocket\\?.dll"
  local socket = require("socket")
  local lfs = require("lfs")
  local dxgui = require("dxgui")
  local DialogLoader = require("DialogLoader")
  local Skin = require("Skin")
  local LINES = 6

  local rx = socket.udp()
  if not rx:setsockname("127.0.0.1", 47812) then
    net.log("[Ogma] port 47812 occupé, pas de sous-titres")
    return
  end
  rx:settimeout(0)
  local tx = socket.udp()
  tx:settimeout(0)
  local function send(s) tx:sendto(s, "127.0.0.1", 47811) end

  local window, failed, skins, rows = nil, false, {}, {}
  local shown, untilT, beat = false, 0, -10

  local function create()
    window = DialogLoader.spawnDialogFromFile(lfs.writedir() .. "Scripts\\Ogma\\OgmaSubtitles.dlg")
    skins = { a = window.Amber:getSkin(), w = window.White:getSkin(), r = window.Red:getSkin(), g = window.Green:getSkin() }
    for i = 1, LINES do rows[i] = window["Line" .. i] end
    for _, n in ipairs({ "Amber", "White", "Red", "Green" }) do window[n]:setVisible(false) end
    window:setSkin(Skin.windowSkinChatMin())
    window:setHasCursor(false)
    window:setVisible(true) -- une fenêtre rendue invisible est détruite par DCS
    window:setSize(0, 0)
  end

  local function hide()
    if not window or not shown then return end
    shown = false
    for i = 1, LINES do rows[i]:setVisible(false) end
    window:setSize(0, 0) -- ne prend pas les clics quand rien n'est affiché
  end

  local function show(dur, pos, size, lines)
    if not window then return end
    local w, h = dxgui.GetScreenSize()
    local lh = math.floor(size * 1.5)
    local width = math.min(math.floor(size * 40), w)
    local n = math.min(#lines, LINES)
    local y = pos == "centre" and math.floor(h * 0.3) or pos == "bas" and math.floor(h * 0.78) - n * lh or math.floor(h * 0.06)
    window:setBounds(math.floor((w - width) / 2), y, width, n * lh)
    for i = 1, LINES do
      local l = lines[i]
      if l then
        local skin = skins[l:sub(1, 1)] or skins.w
        skin.skinData.states.released[1].text.fontSize = size
        rows[i]:setSkin(skin)
        rows[i]:setBounds(0, (i - 1) * lh, width, lh)
        rows[i]:setText(l:sub(2))
      end
      rows[i]:setVisible(l ~= nil)
    end
    shown, untilT = true, socket.gettime() + dur
  end

  local function handle(s)
    local head, body = s:match("^([^\n]*)\n?(.*)$")
    local part = {}
    for v in (head .. "\t"):gmatch("([^\t]*)\t") do part[#part + 1] = v end
    if part[1] == "S" then
      local lines = {}
      for l in (body .. "\n"):gmatch("([^\n]*)\n") do if l ~= "" then lines[#lines + 1] = l end end
      show(tonumber(part[2]) or 5, part[3], tonumber(part[4]) or 20, lines)
    elseif part[1] == "H" then
      hide()
    elseif part[1] == "C" then
      local id = tonumber(part[2]) or 0
      if id > 0 and DCS.isServer() and id ~= net.get_my_player_id() then
        net.send_chat_to(body, id)
      else
        net.recv_chat(body, 0) -- affiché sur ce PC seulement
      end
    end
  end

  local function esc(s) return (tostring(s or ""):gsub('[%c"\\]', " ")) end

  local h = {}
  function h.onSimulationFrame()
    if not window and not failed then
      local ok, err = pcall(create)
      if not ok then
        failed = true
        net.log("[Ogma] fenêtre : " .. tostring(err))
      end
    end
    local now = socket.gettime()
    if now - beat > 3 or now < beat then
      beat = now
      send('{"k":"h","v":1,"ok":' .. tostring(not failed) .. "}")
    end
    for _ = 1, 5 do
      local s = rx:receive()
      if not s then break end
      local ok, err = pcall(handle, s)
      if not ok then net.log("[Ogma] message : " .. tostring(err)) end
    end
    if shown and now > untilT then pcall(hide) end
  end
  function h.onSimulationStop() pcall(hide) end

  -- Seulement les messages adressés à l'ATC : « atc request taxi ».
  function h.onChatMessage(message, from)
    pcall(function()
      local t = tostring(message or ""):match("^%s*[@/%-]?[aA][tT][cC][%s,:]+(.+)$")
      if not t then return end
      local me = net.get_my_player_id()
      if from ~= me and not DCS.isServer() then return end
      send(string.format('{"k":"c","own":%s,"id":"%s","pilot":"%s","text":"%s"}', tostring(from == me), esc(from), esc(net.get_name(from)), esc(t):sub(1, 300)))
    end)
  end
  DCS.setUserCallbacks(h)
  net.log("[Ogma] sous-titres prêts")
end

local ok, err = pcall(load)
if not ok then net.log("[Ogma] chargement : " .. tostring(err)) end
