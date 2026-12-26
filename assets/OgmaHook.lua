-- Ogma : affiche dans DCS les sous-titres de l'ATC et transmet à Ogma les
-- messages du chat qui commencent par « atc ». Échange en UDP sur ce PC
-- seulement (127.0.0.1). Lit aussi la météo de la mission. Ne modifie rien dans
-- le jeu, ni dans la mission sauf si tu coches « Commander les avions IA » dans
-- Ogma : il n'envoie alors que les ordres de la liste ORDERS, en solo ou sur ta
-- propre partie.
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

  -- Ordres aux avions IA. Le code est celui de OgmaMission.lua, rien d'autre.
  local function q(s) return string.format("%q", (tostring(s or ""):gsub("[%c]", " "))) end
  local HOW = { cover = true, quiet = true, attack = true, orbit = true, home = true }
  local ORDERS = {
    ping = function() return "" end,
    hold = function(a) return "OGMA_M.hold(" .. q(a) .. ")" end,
    go = function(a) return "OGMA_M.go(" .. q(a) .. ")" end,
    train = function(a, b) return "OGMA_M.train(" .. tostring(a == "1") .. "," .. q(b) .. ")" end,
    escort = function(a, b) return "OGMA_M.escort(" .. tostring(a == "1") .. "," .. q(b) .. ")" end,
    order = function(a, b) return HOW[a] and "OGMA_M.order(" .. q(a) .. "," .. q(b) .. ")" end,
  }
  local code
  local function order(verb, a, b)
    local st = "ok"
    if DCS.isMultiplayer and DCS.isMultiplayer() and not DCS.isServer() then
      st = "client"
    else
      local make = ORDERS[verb]
      local call = make and make(a, b)
      if not call then return end
      if not code then
        local f = assert(io.open(lfs.writedir() .. "Scripts\\Ogma\\OgmaMission.lua", "r"))
        code = f:read("*a")
        f:close()
      end
      local r = net.dostring_in("mission", 'return "ogma"')
      if not tostring(r):find("ogma") then
        st = "ferme" -- DCS interdit aux scripts de parler à la mission
      elseif verb ~= "ping" then
        local text = "if not (OGMA_M and OGMA_M.v == 1) then\n" .. code .. "\nend\n" .. call
        net.dostring_in("mission", "a_do_script(" .. string.format("%q", text) .. ")")
      end
    end
    send('{"k":"x","text":"' .. st .. '"}')
  end

  local function handle(s)
    local head, body = s:match("^([^\n]*)\n?(.*)$")
    local part = {}
    for v in (head .. "\t"):gmatch("([^\t]*)\t") do part[#part + 1] = v end
    if part[1] == "S" then
      local lines = {}
      for l in (body .. "\n"):gmatch("([^\n]*)\n") do if l ~= "" then lines[#lines + 1] = l end end
      show(tonumber(part[2]) or 5, part[3], tonumber(part[4]) or 20, lines)
    elseif part[1] == "X" then
      order(part[2], part[3], part[4])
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

  -- Météo de la mission chargée, lue une fois puis renvoyée toutes les 3 s.
  local wx, fogs
  local function readWeather()
    wx, fogs = "", nil
    local w = DCS.getCurrentMission().mission.weather
    local p = { '"dyn":' .. tostring(w.atmosphere_type == 1) }
    local function num(k, v)
      v = tonumber(v)
      if v and v == v and math.abs(v) < 1e9 then p[#p + 1] = string.format('"%s":%.3f', k, v) end
    end
    num("t", w.season and w.season.temperature)
    num("mmhg", w.qnh)
    num("vis", w.visibility and w.visibility.distance)
    local g = w.wind and w.wind.atGround
    if g and tonumber(g.speed) and tonumber(g.dir) then -- dir : vers où souffle le vent
      num("wn", g.speed * math.cos(math.rad(g.dir)))
      num("we", g.speed * math.sin(math.rad(g.dir)))
    end
    local c = w.clouds
    if c then
      num("base", c.base)
      num("dens", c.density)
      p[#p + 1] = '"prec":' .. math.floor(tonumber(c.iprecptns) or 0)
      p[#p + 1] = '"preset":"' .. esc(c.preset) .. '"'
    end
    if w.enable_dust then num("dust", w.dust_density) end
    if w.enable_fog and w.fog then
      fogs = { { time = 0, visibility = w.fog.visibility, thickness = w.fog.thickness } }
    elseif type(w.fog2) == "table" and type(w.fog2.manual) == "table" then
      fogs = w.fog2.manual
    end
    wx = table.concat(p, ",")
  end
  local function sendWeather()
    if not wx then
      local ok, err = pcall(readWeather)
      if not ok then net.log("[Ogma] météo de la mission illisible : " .. tostring(err)) end
    end
    if wx == "" then return end
    local s, best = wx, nil
    pcall(function()
      local t = DCS.getModelTime()
      for _, f in pairs(fogs or {}) do
        if (tonumber(f.time) or 0) <= t and (not best or f.time >= best.time) then best = f end
      end
      if best and tonumber(best.visibility) and tonumber(best.thickness) and best.thickness > 0 then
        s = s .. string.format(',"fog":%.0f,"fogtop":%.0f', best.visibility, best.thickness)
      end
    end)
    send('{"k":"m",' .. s .. "}")
  end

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
      sendWeather()
    end
    for _ = 1, 5 do
      local s = rx:receive()
      if not s then break end
      local ok, err = pcall(handle, s)
      if not ok then net.log("[Ogma] message : " .. tostring(err)) end
    end
    if shown and now > untilT then pcall(hide) end
  end
  function h.onSimulationStop() pcall(hide) wx = nil end
  function h.onMissionLoadEnd() wx = nil end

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
