-- Ogma : fenêtre dans DCS. Elle montre ce qu'Ogma lui envoie et lui renvoie les
-- boutons cliqués, sur ce PC seulement. Ne lit rien et ne change rien dans le jeu.
return function(send)
  local lfs = require("lfs")
  local dxgui = require("dxgui")
  local DialogLoader = require("DialogLoader")
  local Skin = require("Skin")
  local socket = require("socket")
  local ROWS, BUTTONS, HEAD = 16, 8, 20

  local window, normal, small, failed
  local rows, buttons, skins, act = {}, {}, {}, {}
  local open, body, size, lost, last = false, "", 16, "", 0
  local x, y, key, known, drawn = nil, nil, "", {}, ""
  local P = {}

  local function esc(s) return (tostring(s or ""):gsub('[%c"\\]', " ")) end

  local function clamp()
    local w, h = dxgui.GetScreenSize()
    local a, b = window:getSize()
    x = math.floor(math.max(0, math.min(x, w - a)))
    y = math.floor(math.max(0, math.min(y, h - b)))
  end

  local function sized(skin, n)
    for _, st in pairs(skin.skinData.states or {}) do
      for _, s in pairs(st) do if type(s) == "table" and s.text then s.text.fontSize = n end end
    end
    return skin
  end

  local function draw(text)
    if drawn == text then return end
    drawn = text
    local lh, width = math.floor(size * 1.45), size * 28
    local r, b, top, col = 0, 0, 0, 0
    for l in (text .. "\n"):gmatch("([^\n]*)\n") do
      local kind = l:sub(1, 1)
      if kind == "B" and b < BUTTONS then
        -- B, large ou non, ordre, texte à dire, libellé
        local wide, id, say, label = l:match("^B(%d)\t([^\t]*)\t([^\t]*)\t(.*)$")
        if wide then
          b = b + 1
          act[b] = { id, say }
          if wide == "1" and col == 1 then top, col = top + lh + 8, 0 end
          local w = wide == "1" and width - 8 or math.floor(width / 2) - 6
          buttons[b]:setSkin(sized(buttons[b]:getSkin(), math.floor(size * 0.85)))
          buttons[b]:setBounds(4 + col * math.floor(width / 2), top + 4, w, lh + 4)
          buttons[b]:setText(label)
          buttons[b]:setVisible(true)
          col = (wide == "1" or col == 1) and 0 or 1
          if col == 0 then top = top + lh + 8 end
        end
      elseif l ~= "" and r < ROWS and b == 0 then
        r = r + 1
        rows[r]:setSkin(sized(skins[kind] or skins.w, kind == "d" and math.floor(size * 0.85) or size))
        rows[r]:setBounds(0, top, width, lh)
        rows[r]:setText(" " .. l:sub(2))
        rows[r]:setVisible(true)
        top = top + lh
      end
    end
    for i = r + 1, ROWS do rows[i]:setVisible(false) end
    for i = b + 1, BUTTONS do buttons[i]:setVisible(false) act[i] = nil end
    if col == 1 then top = top + lh + 8 end
    window:setSize(width, HEAD + top + 6)
    clamp()
    window:setPosition(x, y)
  end

  local function hide()
    for i = 1, ROWS do rows[i]:setVisible(false) end
    for i = 1, BUTTONS do buttons[i]:setVisible(false) end
    window:setSkin(small)
    window:setHasCursor(false)
    window:setSize(10, 10) -- une fenêtre rendue invisible est détruite par DCS
    drawn = ""
  end

  local function toggle(v)
    open = v
    if open then
      window:setSkin(normal)
      window:setHasCursor(true)
      draw(body)
    else
      hide()
    end
    send('{"k":"w","ok":' .. tostring(open) .. "}")
  end

  local function create(px, py)
    window = DialogLoader.spawnDialogFromFile(lfs.writedir() .. "Scripts\\Ogma\\OgmaPanel.dlg")
    normal, small = window:getSkin(), Skin.windowSkinChatMin()
    for k, n in pairs({ a = "Amber", w = "White", r = "Red", g = "Green", d = "Dim" }) do
      skins[k] = window[n]:getSkin()
      window[n]:setVisible(false)
    end
    for i = 1, ROWS do rows[i] = window["Row" .. i] end
    for i = 1, BUTTONS do
      buttons[i] = window["Button" .. i]
      buttons[i]:addMouseUpCallback(function()
        local c = open and act[i]
        if c then send('{"k":"b","id":"' .. esc(c[1]) .. '","text":"' .. esc(c[2]) .. '"}') end
      end)
    end
    local w, h = dxgui.GetScreenSize()
    x = px >= 0 and px or w - size * 28 - 40
    y = py >= 0 and py or math.floor(h * 0.2)
    window:setBounds(x, y, 10, 10)
    window:setVisible(true)
    clamp()
    window:addPositionCallback(function(self)
      local a, b = self:getPosition()
      if not open or a == x and b == y then return end
      x, y = a, b
      clamp()
      if x ~= a or y ~= b then self:setPosition(x, y) end
      send(string.format('{"k":"q","x":%d,"y":%d}', x, y))
    end)
    hide()
  end

  -- W, touche, taille, x, y, ouverte, puis une ligne par rangée ou par bouton.
  function P.update(part, text)
    if failed then return end
    size = math.max(10, math.min(40, tonumber(part[3]) or 16))
    lost, last = part[7] or "", socket.gettime()
    if not window then
      local ok, err = pcall(create, tonumber(part[4]) or -1, tonumber(part[5]) or -1)
      if not ok then
        failed = true
        net.log("[Ogma] fenêtre d'Ogma : " .. tostring(err))
        return
      end
      body = text
      if part[6] == "1" then toggle(true) end
    end
    key = part[2] or ""
    if key ~= "" and not known[key] then
      known[key] = true
      local mine = key
      window:addHotKeyCallback(mine, function() if key == mine then toggle(not open) end end)
    end
    if key == "" and open then toggle(false) end
    body = text
    if open then draw(body) end
  end

  function P.frame(now)
    if open and lost ~= "" and now - last > 8 then draw("r" .. lost) end
  end

  function P.stop() if window then hide() open = false end end

  return P
end
