-- Ogma : affiche dans DCS les sous-titres de l'ATC et sa fenêtre, et transmet à Ogma les
-- messages du chat qui commencent par « atc ». Échange en UDP sur ce PC
-- seulement (127.0.0.1). Lit aussi la carte et la météo de la mission, les canaux
-- radio des avions, l'indicatif de l'AWACS et les zones interdites ou de tir. Ne modifie rien dans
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

  -- La fenêtre d'Ogma est à part : une erreur chez elle laisse les sous-titres.
  local panel
  local fine, why = pcall(function() panel = assert(loadfile(lfs.writedir() .. "Scripts\\Ogma\\OgmaPanel.lua"))()(send) end)
  if not fine then net.log("[Ogma] fenêtre d'Ogma : " .. tostring(why)) end

  -- « Démarrer Ogma avec DCS » : Ogma écrit lui-même son chemin dans ce fichier
  -- quand la case est cochée, et l'efface sinon.
  pcall(function()
    local f = io.open(lfs.writedir() .. "Scripts\\Ogma\\demarrer.txt", "r")
    if not f then return end
    local exe = f:read("*l")
    f:close()
    if exe and exe:match('^%a:\\[^"%%%c]+%.[eE][xX][eE]$') and lfs.attributes(exe, "mode") == "file" then
      os.execute('start "" "' .. exe .. '" -avec-dcs')
    end
  end)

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
    elseif part[1] == "W" then
      if panel then panel.update(part, body) end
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

  -- Canaux radio préréglés des avions pilotables, lus dans la mission chargée.
  -- Un message par type si tous ses avions ont les mêmes, un pour ton avion.
  local units, kinds, busy, eyes
  local function list(v) return type(v) == "table" and v or {} end
  local function channels(u)
    local out = {}
    for r = 1, 4 do
      local radio = type(u.Radio) == "table" and u.Radio[r]
      if type(radio) ~= "table" then break end
      local ch, last = {}, 0
      for k in pairs(list(radio.channels)) do
        if type(k) == "number" and k > last and k <= 40 then last = k end
      end
      for i = 1, last do
        local f = tonumber(radio.channels[i])
        if not f or f ~= f or list(radio.modulations)[i] == 1 then f = 0 end -- AM seulement
        ch[i] = string.format("%.3f", f)
      end
      out[r] = "[" .. table.concat(ch, ",") .. "]"
    end
    return "[" .. table.concat(out, ",") .. "]"
  end
  local function names(t, out, depth)
    for k, v in pairs(list(t)) do
      if type(k) == "string" then out[#out + 1] = k end
      if type(v) == "string" then out[#out + 1] = v elseif depth < 4 then names(v, out, depth + 1) end
    end
    return out
  end
  local function readUnits()
    units, kinds, busy, eyes = {}, {}, "", {}
    local seen, av = {}, {}
    local function take(f)
      f = tonumber(f)
      if f and f > 1e6 then f = f / 1e6 end
      if f and f >= 100 and f <= 400 and not seen[f] and #av < 80 then seen[f] = true av[#av + 1] = string.format("%.3f", f) end
    end
    for name, side in pairs(list(DCS.getCurrentMission().mission.coalition)) do
      for _, country in pairs(list(list(side).country)) do
        for _, cat in ipairs({ "plane", "helicopter", "ship" }) do
          for _, g in pairs(list(list(country[cat]).group)) do
            take(g.frequency)
            for _, u in pairs(list(g.units)) do
              if cat == "ship" then take(u.frequency) end
              -- Indicatif de l'AWACS : « Overlord11 ». Les Russes n'ont qu'un numéro.
              local call = g.task == "AWACS" and type(u.callsign) == "table" and tostring(u.callsign.name or ""):match("^%a+")
              if call and u.skill ~= "Client" and u.skill ~= "Player" then
                eyes[#eyes + 1] = { name = call, side = name, late = g.lateActivation and 1 or 0 }
              end
              if u.skill == "Player" or u.skill == "Client" then
                local c = { type = tostring(u.type), ch = channels(u), dtc = "", player = u.skill == "Player", side = name }
                if type(u.DTC) == "table" and u.DTC.AutoLoad then c.dtc = table.concat(names(u.DTC.Cartridges, {}, 0), "|") end
                units[tostring(u.unitId)] = c
                if kinds[c.type] == nil then kinds[c.type] = c.ch elseif kinds[c.type] ~= c.ch then kinds[c.type] = false end
              end
            end
          end
        end
      end
    end
    busy = table.concat(av, ",")
  end
  local function mine()
    local ok, id = pcall(function() return DCS.getPlayerUnit and DCS.getPlayerUnit() end)
    if ok and id and units[tostring(id)] then return units[tostring(id)] end
    ok, id = pcall(function() return net.get_player_info(net.get_my_player_id(), "slot") end)
    id = ok and tostring(id or ""):match("^(%d+)")
    if id and units[id] then return units[id] end
    local one, n = nil, 0
    for _, u in pairs(units) do if u.player then one, n = u, n + 1 end end
    if n == 1 then return one end
  end
  -- Joueurs du même avion : leur place porte le même numéro, « 2744 » puis « 2744_2 ».
  local crewed = false
  local function sendCrew()
    local me = net.get_my_player_id()
    local function plane(id) return tostring(net.get_player_info(id, "slot") or ""):match("^(%d+)") end
    local at, l = plane(me), {}
    for _, id in pairs(at and list(net.get_player_list()) or {}) do
      if id ~= me and plane(id) == at then l[#l + 1] = '"' .. esc(net.get_name(id)) .. '"' end
    end
    if #l > 0 or crewed then send('{"k":"y","who":[' .. table.concat(l, ",") .. "]}") end
    crewed = #l > 0
  end
  local function sendPresets()
    if not units then
      local ok, err = pcall(readUnits)
      if not ok then units, kinds = {}, {} net.log("[Ogma] presets de la mission illisibles : " .. tostring(err)) end
    end
    local function one(kind, ch, own, more)
      if ch and ch:find("%d") then
        send(string.format('{"k":"p","type":"%s","own":%s,"ch":%s,"av":[%s]%s}', esc(kind), tostring(own), ch, busy, more or ""))
      end
    end
    for kind, ch in pairs(kinds) do one(kind, ch, false) end
    local me, more = mine(), ""
    local best, mixed
    for _, a in ipairs(eyes or {}) do
      if not me or a.side == me.side then
        mixed = mixed or best and best.side ~= a.side
        if not best or a.late < best.late then best = a end
      end
    end
    if best and not mixed then send('{"k":"a","text":"' .. esc(best.name) .. '"}') end
    if me then
      if me.dtc ~= "" then
        local ok, file = pcall(DCS.getMissionFilename)
        if ok and file then more = string.format(',"dtc":"%s","file":"%s"', esc(me.dtc), esc((tostring(file):gsub("\\", "/")))) end
      end
      one(me.type, me.ch, true, more)
    end
  end

  -- Ce que le serveur autorise, et si la partie est la tienne.
  local function sendRights()
    local part = {}
    local function one(k, f, ...)
      if type(f) ~= "function" then return end
      local ok, v = pcall(f, ...)
      if ok then part[#part + 1] = '"' .. k .. '":' .. tostring(v and true or false) end
    end
    local E = type(Export) == "table" and Export or {}
    one("own", E.LoIsOwnshipExportAllowed)
    one("obj", E.LoIsObjectExportAllowed)
    one("mp", DCS.isMultiplayer)
    one("host", DCS.isServer)
    if #part > 0 then send('{"k":"e",' .. table.concat(part, ",") .. "}") end
  end

  -- Carte de la mission : deux cartes peuvent contenir le même terrain.
  local function sendTheatre()
    local ok, name = pcall(function() return DCS.getCurrentMission().mission.theatre end)
    send('{"k":"t","text":"' .. (ok and esc(name) or "") .. '"}')
  end

  -- Zones de la mission dont le nom évoque une interdiction ou un champ de tir :
  -- zones de déclenchement, et dessins communs, neutres ou de ton camp. Ogma
  -- décide ensuite d'après le nom exact.
  local areas, seen
  local HINT = { "fly", "nfz", "roz", "restrict", "prohib", "forbid", "interdi", "range", "tir" }
  local function camp()
    local me = units and mine()
    if me then return me.side end
    local ok, n = pcall(function() return net.get_player_info(net.get_my_player_id(), "side") end)
    return ok and ({ "red", "blue" })[tonumber(n) or 0] or ""
  end
  local function hinted(name)
    name = tostring(name or ""):lower()
    for _, w in ipairs(HINT) do if name:find(w, 1, true) then return true end end
    return false
  end
  local function readAreas()
    local geo = Export.LoLoCoordinatesToGeoCoordinates
    local m, out = DCS.getCurrentMission().mission, {}
    local function add(name, cx, cy, radius, pts)
      if #out >= 60 or not cx or not cy then return end
      local c = geo(cx, cy)
      if type(c) ~= "table" or not c.latitude then return end
      local l = {}
      for i, p in ipairs(pts or {}) do
        local g = i <= 80 and tonumber(p[1]) and tonumber(p[2]) and geo(p[1], p[2])
        if g and g.latitude then l[#l + 1] = string.format("[%.6f,%.6f]", g.latitude, g.longitude) end
      end
      if not (radius and radius > 0) and #l < 3 then return end
      out[#out + 1] = string.format('"text":"%s","lat":%.6f,"lon":%.6f,"radius":%.0f,"pts":[%s]', esc(name), c.latitude, c.longitude, #l < 3 and radius or 0, table.concat(l, ","))
    end
    for _, z in pairs(list(list(m.triggers).zones)) do
      if hinted(z.name) then
        local v = {}
        for _, p in ipairs(z.type == 2 and list(z.verticies) or {}) do v[#v + 1] = { p.x, p.y } end
        add(z.name, tonumber(z.x), tonumber(z.y), tonumber(z.radius), v)
      end
    end
    local side = camp()
    for _, layer in pairs(list(list(m.drawings).layers)) do
      local who = tostring(layer.name):lower()
      for _, o in pairs((who == "common" or who == "neutral" or who == side) and list(layer.objects) or {}) do
        local x, y = tonumber(o.mapX), tonumber(o.mapY)
        if x and y and o.visible ~= false and hinted(o.name) then
          local kind, v = o.primitiveType == "Line" and o.closed and "free" or o.primitiveType == "Polygon" and o.polygonMode, {}
          local a = math.rad(tonumber(o.angle) or 0)
          local function turned(dx, dy) v[#v + 1] = { x + dx * math.cos(a) - dy * math.sin(a), y + dx * math.sin(a) + dy * math.cos(a) } end
          if kind == "free" then
            for _, p in ipairs(list(o.points)) do v[#v + 1] = { x + (tonumber(p.x) or 0), y + (tonumber(p.y) or 0) } end
          elseif kind == "rect" then
            local n, e = (tonumber(o.height) or 0) / 2, (tonumber(o.width) or 0) / 2
            turned(-n, e) turned(n, e) turned(n, -e) turned(-n, -e)
          elseif kind == "oval" then
            for i = 0, 35 do turned((tonumber(o.r1) or 0) * math.cos(i * math.pi / 18), (tonumber(o.r2) or 0) * math.sin(i * math.pi / 18)) end
          end
          if kind == "circle" or #v > 2 then add(o.name, x, y, kind == "circle" and tonumber(o.radius) or 0, v) end
        end
      end
    end
    areas = out
  end
  local function sendAreas()
    if not areas or seen ~= camp() then -- le camp n'est connu qu'une fois en place
      seen = camp()
      local ok, err = pcall(readAreas)
      if not ok then areas = {} net.log("[Ogma] zones de la mission illisibles : " .. tostring(err)) end
    end
    for i, s in ipairs(areas) do send('{"k":"z","n":' .. i .. "," .. s .. "}") end
    send('{"k":"z","n":' .. #areas .. ',"end":true}')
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
      pcall(sendTheatre)
      pcall(sendRights)
      pcall(sendPresets)
      pcall(sendCrew)
      pcall(sendAreas)
    end
    for _ = 1, 5 do
      local s = rx:receive()
      if not s then break end
      local ok, err = pcall(handle, s)
      if not ok then net.log("[Ogma] message : " .. tostring(err)) end
    end
    if panel then pcall(panel.frame, now) end
    if shown and now > untilT then pcall(hide) end
  end
  function h.onSimulationStop() pcall(hide) if panel then pcall(panel.stop) end wx, units, areas = nil, nil, nil end
  function h.onMissionLoadEnd() wx, units, areas = nil, nil, nil end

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
