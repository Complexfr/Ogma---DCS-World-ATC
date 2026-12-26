  -- Ogma, côté mission : avions IA mis en attente, escorte, missiles arrêtés
  -- avant l'impact. Envoyé par OgmaHook.lua seulement si l'option est cochée.
  -- N'agit jamais sur l'avion d'un joueur.
  OGMA_M = { v = 1, held = {}, shots = {} }
  local M = OGMA_M

  local function player(name)
    for _, side in ipairs({ 2, 1, 0 }) do
      for _, u in ipairs(coalition.getPlayers(side) or {}) do
        if name == "" or u:getPlayerName() == name then return u end
      end
    end
    return world.getPlayer and world.getPlayer() or nil
  end

  -- Avion IA en vol portant ce nom, avec son groupe.
  local function robot(name)
    local u = Unit.getByName(name)
    if not u or not u:isExist() or u:getPlayerName() or not u:inAir() then return end
    local cat = u:getDesc().category
    if cat ~= Unit.Category.AIRPLANE then return end
    for _, x in ipairs(u:getGroup():getUnits()) do
      if x:getPlayerName() then return end
    end
    return u, u:getGroup()
  end

  function M.go(name)
    local h = M.held[name]
    M.held[name] = nil
    if h and h.group:isExist() then h.group:getController():popTask() end
  end

  -- Attente sur place, à la même altitude. Levée d'office après cinq minutes.
  function M.hold(name)
    local u, g = robot(name)
    if not u or M.held[name] then return end
    local p, v = u:getPoint(), u:getVelocity()
    local speed = math.max(70, math.sqrt(v.x * v.x + v.z * v.z))
    g:getController():pushTask({ id = "Orbit", params = { pattern = "Circle", point = { x = p.x, y = p.z }, speed = speed, altitude = p.y } })
    local h = { group = g }
    M.held[name] = h
    timer.scheduleFunction(function() if M.held[name] == h then M.go(name) end end, nil, timer.getTime() + 300)
  end

  -- ---- Escorte ----
  local MISSILE, SHORT = "{40EF17B7-F508-45de-8566-6FFECC0C1AB8}", "{6CEB49FC-DED8-4DED-B053-E1F033FF72D3}"
  local ALAMO, ARCHER = "{E8069896-8435-4B90-95C0-01A03AE6E400}", "{FBC29BFE-3D24-4C64-B81D-941239D12249}"
  local function load(t)
    local p = {}
    for i, c in pairs(t) do p[i] = { CLSID = c } end
    return p
  end
  local PLANES = {
    blue = { "F-15C", 6103, load({ [1] = SHORT, [3] = MISSILE, [4] = MISSILE, [5] = MISSILE, [7] = MISSILE, [8] = MISSILE, [9] = MISSILE, [11] = SHORT }) },
    red = { "Su-27", 9400, load({ [1] = ARCHER, [2] = ARCHER, [4] = ALAMO, [5] = ALAMO, [6] = ALAMO, [7] = ALAMO, [9] = ARCHER, [10] = ARCHER }) },
    oldblue = { "P-51D-30-NA", 732, {} },
    oldred = { "Bf-109K-4", 296, {} },
  }

  local function escort()
    local g = Group.getByName("Ogma Escort")
    if g and g:isExist() and #g:getUnits() > 0 then return g end
  end

  local ROE = { free = 0, back = 3 }
  local function roe(c, v) c:setOption(AI.Option.Air.id.ROE, v) end

  function M.escort(old, name)
    local u = player(name)
    if not u then return end
    if escort() then return M.order("cover", name) end
    local p, v = u:getPoint(), u:getVelocity()
    local n = math.sqrt(v.x * v.x + v.z * v.z)
    local dx, dz = 1, 0
    if n > 20 then dx, dz = v.x / n, v.z / n end
    local side = u:getCoalition() == 1 and "red" or "blue"
    local t = PLANES[(old and "old" or "") .. side]
    local ground = land.getHeight({ x = p.x, y = p.z })
    local alt = math.max(p.y, ground + 1500)
    local speed = math.max(old and 110 or 180, n)
    local units = {}
    for i = 1, 2 do
      local x, z = p.x - dx * 3000 - dz * 200 * i, p.z - dz * 3000 + dx * 200 * i
      units[i] = {
        name = "Ogma Escort-" .. i, type = t[1], x = x, y = z, alt = alt, alt_type = "BARO", speed = speed, skill = "High",
        heading = math.atan2(dz, dx), payload = { fuel = t[2], flare = 60, chaff = 60, gun = 100, pylons = t[3] },
        callsign = side == "red" and 700 + i or { 1, 9, i, name = "Enfield9" .. i },
      }
    end
    coalition.addGroup(u:getCountry(), Group.Category.AIRPLANE, {
      name = "Ogma Escort", task = "Escort", start_time = 0, units = units, x = units[1].x, y = units[1].y,
      route = { points = { { type = "Turning Point", action = "Turning Point", x = units[1].x, y = units[1].y, alt = alt, alt_type = "BARO", speed = speed,
        task = { id = "ComboTask", params = { tasks = {} } } } } },
    })
    -- Un groupe neuf n'accepte pas d'ordre tout de suite.
    timer.scheduleFunction(function() M.order("cover", name) end, nil, timer.getTime() + 2)
  end

  function M.order(what, name)
    local g, u = escort(), player(name)
    if not g or not u then return end
    local c = g:getController()
    if what == "home" then
      local p, best, bd = g:getUnit(1):getPoint(), nil, math.huge
      for _, a in ipairs(coalition.getAirbases(g:getCoalition())) do
        local q = a:getPoint()
        local d = (q.x - p.x) ^ 2 + (q.z - p.z) ^ 2
        if a:getDesc().category == Airbase.Category.AIRDROME and d < bd then best, bd = a, d end
      end
      if not best then return end
      local q = best:getPoint()
      roe(c, ROE.back)
      c:setTask({ id = "Mission", params = { airborne = true, route = { points = {
        { type = "Turning Point", action = "Turning Point", x = p.x, y = p.z, alt = p.y, alt_type = "BARO", speed = 200 },
        { type = "Land", action = "Landing", x = q.x, y = q.z, alt = q.y, alt_type = "BARO", speed = 140, airdromeId = best:getID() },
      } } } })
    elseif what == "orbit" then
      local p = u:getPoint()
      roe(c, ROE.back)
      c:setTask({ id = "Orbit", params = { pattern = "Circle", point = { x = p.x, y = p.z }, speed = 180, altitude = p.y } })
    elseif what == "attack" then
      roe(c, ROE.free)
      c:setTask({ id = "EngageTargets", params = { targetTypes = { "Planes", "Helicopters" }, maxDistEnabled = true, maxDist = 90000, priority = 0 } })
    else -- cover : te suit et tire sur ce qui approche ; quiet : te suit sans tirer
      roe(c, what == "quiet" and ROE.back or ROE.free)
      c:setTask({ id = "Escort", params = { groupId = u:getGroup():getID(), pos = { x = -300, y = 0, z = 250 }, lastWptIndexFlag = false,
        engagementDistMax = what == "quiet" and 0 or 45000, targetTypes = { "Planes", "Helicopters" } } })
    end
  end

  -- ---- Entraîneur missile : arrêté juste avant l'impact ----
  local function watch()
    if not M.training then M.shots = {} return end
    local u = player(M.trainee)
    for i = #M.shots, 1, -1 do
      local w = M.shots[i]
      if not w:isExist() then
        table.remove(M.shots, i)
      elseif u and u:isExist() then
        local p, q, a, b = w:getPoint(), u:getPoint(), w:getVelocity(), u:getVelocity()
        local dx, dy, dz = q.x - p.x, q.y - p.y, q.z - p.z
        local d = math.sqrt(dx * dx + dy * dy + dz * dz)
        local closing = ((a.x - b.x) * dx + (a.y - b.y) * dy + (a.z - b.z) * dz) / math.max(d, 1)
        if d < math.max(80, closing * 0.15) then
          w:destroy()
          table.remove(M.shots, i)
        end
      end
    end
    return timer.getTime() + (#M.shots > 0 and 0.03 or 0.5)
  end

  local handler = {}
  function handler:onEvent(ev)
    if not M.training or ev.id ~= world.event.S_EVENT_SHOT or not ev.weapon or not ev.weapon:isExist() then return end
    local u = player(M.trainee)
    if not u or ev.initiator and ev.initiator.getName and ev.initiator:getName() == u:getName() then return end
    if ev.weapon:getDesc().category == Weapon.Category.MISSILE then M.shots[#M.shots + 1] = ev.weapon end
  end

  function M.train(on, name)
    M.trainee = name
    if on and not M.training then
      M.training = true
      if not M.hooked then M.hooked = true world.addEventHandler(handler) end
      timer.scheduleFunction(watch, nil, timer.getTime() + 0.5)
    end
    M.training = on
  end
