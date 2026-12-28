-- Trafic continu, écrit par Ogma dans la mission. Tourne chez l'hôte.
-- « pool » contient les vols possibles : kind (arr, dep, loc), cat, data.
local T = { n = 0, turn = 0, live = {}, idx = { arr = 0, dep = 0, loc = 0 }, last = -1e9 }
OgmaTraffic = T
local plan = { "dep", "arr", "arr", "dep", "loc", "arr", "dep" }

local function copy(x)
	if type(x) ~= "table" then return x end
	local y = {}
	for k, v in pairs(x) do y[k] = copy(v) end
	return y
end

local function alt(p) return p.y - land.getHeight({ x = p.x, y = p.z }) end

local function speed(u)
	local v = u:getVelocity()
	return math.sqrt(v.x * v.x + v.y * v.y + v.z * v.z)
end

-- Une place, ou l'entrée d'un arrivant, est libre si personne n'est tout près.
local function free(x, y, air)
	local r = air and 4000 or 35
	for side = 0, 2 do
		for _, cat in pairs({ Group.Category.AIRPLANE, Group.Category.HELICOPTER }) do
			for _, g in pairs(coalition.getGroups(side, cat) or {}) do
				for _, u in pairs(g:getUnits() or {}) do
					if u and u:isExist() then
						local p = u:getPoint()
						if (p.x - x) ^ 2 + (p.z - y) ^ 2 < r * r then return false end
					end
				end
			end
		end
	end
	return true
end

local function spawn(kind)
	local list = pool[kind]
	for _ = 1, #list do
		T.idx[kind] = T.idx[kind] % #list + 1
		local t = list[T.idx[kind]]
		local d = t.data
		if free(d.x, d.y, kind == "arr") then
			T.n = T.n + 1
			d = copy(d)
			d.name = d.name .. " " .. T.n
			d.groupId, d.start_time = nil, 0
			for i, u in pairs(d.units) do
				u.unitId, u.name = nil, d.name .. "-" .. i
			end
			local ok, g = pcall(coalition.addGroup, t.country, Group.Category[t.cat], d)
			if ok and g then
				T.live[d.name] = { born = timer.getTime(), kind = kind }
				return true
			end
			env.warning("Ogma : vol non créé, " .. tostring(g))
		end
	end
	return false
end

-- Retire les vols finis : posés et arrêtés, ou bloqués au sol trop longtemps.
local function sweep(now)
	local n = 0
	for name, s in pairs(T.live) do
		local g = Group.getByName(name)
		local u = g and g:isExist() and g:getUnit(1)
		if not (u and u:isExist()) then
			T.live[name] = nil
		else
			local low, v = alt(u:getPoint()) < 15, speed(u)
			if not low then s.flew, s.still = true, nil end
			if v > 1 then s.still = nil elseif low then s.still = s.still or now end
			local wait = s.flew and 180 or 1200
			if s.still and now - s.still > wait or now - s.born > 3 * 3600 then
				g:destroy()
				T.live[name] = nil
			else
				n = n + 1
			end
		end
	end
	return n
end

local function tick(_, now)
	local ok, err = pcall(function()
		if sweep(now) < most and now - T.last >= every then
			for _ = 1, #plan do
				T.turn = T.turn % #plan + 1
				if #pool[plan[T.turn]] > 0 and spawn(plan[T.turn]) then
					T.last = now
					break
				end
			end
		end
	end)
	if not ok then env.warning("Ogma : trafic, " .. tostring(err)) end
	return now + 10
end

timer.scheduleFunction(tick, nil, timer.getTime() + 5)
