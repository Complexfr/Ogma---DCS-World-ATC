-- Fake DCS for the continuous traffic: arg[1] is the script taken from the mission.
-- Each flight departs, flies 15 minutes, lands and stops; one in seven gets stuck.
local now, groups, made, most, bad = 0, {}, { arr = 0, dep = 0, loc = 0 }, 0, 0
env = { warning = function(s) print("ALERTE " .. s); bad = bad + 1 end }
Group = { Category = { AIRPLANE = 0, HELICOPTER = 1 } }
land = { getHeight = function() return 10 end }
local tasks = {}
timer = { getTime = function() return now end, scheduleFunction = function(f, a, t) tasks[#tasks + 1] = { f, a, t } end }
local function unit(g)
	return {
		isExist = function() return groups[g.name] == g end,
		getPoint = function()
			local up = g.air and now - g.t0 < 900 or not g.air and now - g.t0 > 300 and now - g.t0 < 900
			if g.stuck and not g.air then up = false end
			local far = now - g.t0 > 60 and 5000 + g.id * 50 or 0
			return { x = g.x + far, z = g.y, y = up and 1000 or 11 }
		end,
		getVelocity = function()
			local a = now - g.t0
			local v = (g.stuck and not g.air or a > 1000) and 0 or 80
			return { x = v, y = 0, z = 0 }
		end,
	}
end
function Group.getByName(n) return groups[n] end
coalition = {
	getGroups = function() local l = {} for _, g in pairs(groups) do l[#l + 1] = g end return l end,
	addGroup = function(country, cat, d)
		assert(country == 80 and (cat == 0 or cat == 1))
		assert(not groups[d.name] and d.groupId == nil and #d.units == 1 and d.units[1].unitId == nil)
		assert(#d.route.points >= 2 and d.route.points[1].ETA == 0)
		local k = d.name:match("^%a+")
		k = ({ Arrival = "arr", Departure = "dep", Local = "loc" })[k]
		made[k] = made[k] + 1
		local g = { name = d.name, x = d.x, y = d.y, t0 = now, air = k == "arr" }
		g.id = made.arr + made.dep + made.loc
		g.stuck = g.id % 7 == 0
		g.isExist = function() return groups[g.name] == g end
		g.getUnit = function() return unit(g) end
		g.getUnits = function() return { unit(g) } end
		g.destroy = function() groups[g.name] = nil end
		groups[d.name] = g
		return g
	end,
}
dofile(arg[1])
while now < 12 * 3600 do
	now = now + 1
	for _, t in ipairs(tasks) do
		if t[3] and now >= t[3] then t[3] = t[1](t[2], t[3]) end
	end
	local n = 0
	for _ in pairs(groups) do n = n + 1 end
	if n > most then most = n end
end
print(made.arr, made.dep, made.loc, most, bad)
