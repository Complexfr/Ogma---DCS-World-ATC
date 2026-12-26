-- Fausse mission DCS pour essayer OgmaHook.lua et OgmaMission.lua ensemble.
local dir = arg[1]
local now, queue, out = 0, {}, {}
local function note(...) out[#out + 1] = table.concat({ ... }, " ") end
timer = { getTime = function() return now end, scheduleFunction = function(f, a, t) assert(t > now) queue[#queue + 1] = { f, a, t } end }
local function run(to)
  while now < to do
    now = now + 0.01
    for i = #queue, 1, -1 do
      local q = queue[i]
      if q[3] <= now then
        table.remove(queue, i)
        local n = q[1](q[2], now)
        if n then queue[#queue + 1] = { q[1], q[2], n } end
      end
    end
  end
end
local units, groups = {}, {}
local function ctl(name)
  return { pushTask = function(_, t) assert(t.id and t.params) note("push", name, t.id, t.params.altitude or "") end, popTask = function() note("pop", name) end,
    setOption = function(_, k, v) assert(k == 0) note("roe", name, v) end,
    setTask = function(_, t) assert(t.id and t.params) note("task", name, t.id, t.params.groupId or t.params.route and t.params.route.points[2].airdromeId or "") end }
end
local function group(name, id)
  local g = { units = {}, c = ctl(name) }
  function g:isExist() return true end function g:getUnits() return self.units end function g:getUnit(i) return self.units[i] end
  function g:getController() return self.c end function g:getID() return id end function g:getCoalition() return 2 end
  groups[name] = g
  return g
end
local function unit(name, g, pos, vel, pilot)
  local u = {}
  function u:isExist() return true end function u:getName() return name end function u:getPlayerName() return pilot end function u:inAir() return pos.y > 50 end
  function u:getDesc() return { category = 0 } end function u:getGroup() return g end function u:getCoalition() return 2 end function u:getCountry() return 2 end
  function u:getPoint() return { x = pos.x + vel.x * now, y = pos.y, z = pos.z + vel.z * now } end function u:getVelocity() return vel end
  g.units[#g.units + 1], units[name] = u, u
  return u
end
local me = unit("Moi", group("G1", 11), { x = 0, y = 3000, z = 0 }, { x = 200, y = 0, z = 0 }, 'Bob "x"')
unit("Texaco", group("G2", 12), { x = 9000, y = 900, z = 0 }, { x = -90, y = 0, z = 0 })
unit("Ami", group("G3", 13), { x = 9000, y = 900, z = 0 }, { x = -90, y = 0, z = 0 }, "Bob")
unit("Sol", group("G4", 14), { x = 9000, y = 5, z = 0 }, { x = 0, y = 0, z = 0 })
Unit = { getByName = function(n) return units[n] end, Category = { AIRPLANE = 0 } }
Group = { getByName = function(n) return groups[n] end, Category = { AIRPLANE = 0 } }
Weapon = { Category = { MISSILE = 1 } }
Airbase = { Category = { AIRDROME = 0 } }
AI = { Option = { Air = { id = { ROE = 0 } } } }
land = { getHeight = function() return 100 end }
local handler
world = { event = { S_EVENT_SHOT = 1 }, addEventHandler = function(h) handler = h end }
coalition = { getPlayers = function(s) return s == 2 and { me } or {} end,
  getAirbases = function() return { { getPoint = function() return { x = 5000, y = 10, z = 0 } end, getDesc = function() return { category = 0 } end, getID = function() return 22 end } } end,
  addGroup = function(c, cat, t)
    assert(c == 2 and cat == 0 and t.task and #t.units == 2 and t.units[1].payload.pylons[3].CLSID and t.route.points[1].speed)
    note("spawn", t.units[1].type)
    local g = group(t.name, 99)
    for _, u in ipairs(t.units) do unit(u.name, g, { x = u.x, y = u.alt, z = u.y }, { x = 200, y = 0, z = 0 }) end
  end }

-- Le script d'affichage, avec un DCS qui sait parler à cette mission.
local open, mp, server, inbox, sent = true, false, false, {}, {}
package.preload.socket = function() return { gettime = function() return now end, udp = function()
  return { setsockname = function() return true end, settimeout = function() end, sendto = function(_, s) sent[#sent + 1] = s end, receive = function() return table.remove(inbox, 1) end } end } end
for _, m in ipairs({ "dxgui", "DialogLoader", "Skin" }) do package.preload[m] = function() return {} end end
package.preload.lfs = function() return { writedir = function() return "" end } end
local real = io.open
io.open = function(f, m) return real(dir .. "/" .. f:match("[^\\]+$"), m) end
local cb
DCS = { setUserCallbacks = function(h) cb = h end, isServer = function() return server end, isMultiplayer = function() return mp end }
function a_do_script(s) assert(loadstring(s))() end
net = { log = function(s) note("log", s) end, dostring_in = function(where, s)
  assert(where == "mission")
  if open then return assert(loadstring(s))() end
end }
dofile(dir .. "/OgmaHook.lua")
out = {}
local function say(...)
  inbox[#inbox + 1] = "X\t" .. table.concat({ ... }, "\t")
  cb.onSimulationFrame()
  for _, s in ipairs(sent) do if s:find('"k":"x"') then note(s:match('"text":"(%w+)"')) end end
  sent = {}
  for i = #out, 1, -1 do if out[i]:find("^log") and out[i]:find("fen") then table.remove(out, i) end end
end
local function flush(title) print(title .. ": " .. table.concat(out, "; ")) out = {} end
now = 10
say("ping") flush("ping")
say("hold", "Texaco") say("hold", "Texaco") say("go", "Texaco") say("go", "Texaco") flush("attente")
say("hold", "Ami") say("hold", "Sol") say("hold", "Rien") say("hold", 'x") os.exit(1) --') say("order", "os.exit(1)") say("quit") flush("refus")
say("hold", "Texaco") run(320) flush("levee")
say("escort", "0", 'Bob "x"') run(323) flush("escorte")
say("order", "attack", "") say("order", "quiet", "") say("order", "orbit", "") say("order", "home", "") say("escort", "0", "") flush("ordres")
-- Un missile vers le joueur est détruit avant l'impact, un autre passe loin.
local function missile(name, gap, off)
  local alive, t0 = true, now
  local p = me:getPoint()
  local w = { isExist = function() return alive end, getDesc = function() return { category = 1 } end, destroy = function() alive = false note("detruit", name) end,
    getVelocity = function() return { x = -900, y = 0, z = 0 } end }
  function w:getPoint() return { x = p.x + gap - 900 * (now - t0), y = p.y, z = p.z + off } end
  w.gap = function() local a, b = w:getPoint(), me:getPoint() return math.abs(a.x - b.x) end
  return w
end
local hit = missile("un", 8000, 0)
handler = handler or false
say("train", "1", 'Bob "x"')
handler:onEvent({ id = 1, weapon = hit, initiator = { getName = function() return "Mig" end } })
handler:onEvent({ id = 1, weapon = missile("deux", 8000, 900), initiator = { getName = function() return "Mig" end } })
local mine = missile("mien", 100, 0)
handler:onEvent({ id = 1, weapon = mine, initiator = { getName = function() return "Moi" end } })
run(now + 15)
assert(hit.gap() >= 0) flush("missile")
say("train", "0", "")
handler:onEvent({ id = 1, weapon = missile("trois", 3000, 0) }) run(now + 5) flush("coupe")
open = false say("hold", "Texaco") open, mp = true, true say("hold", "Texaco") server = true say("ping") flush("etat")
