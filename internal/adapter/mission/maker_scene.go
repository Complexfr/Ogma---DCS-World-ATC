package mission

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"

	"ogma/assets"
	"ogma/internal/domain/geo"
)

// carrier places the ship in the nearest open water, facing the wind.
func (k *mizMaker) carrier() error {
	if k.q.Boat == "" {
		return nil
	}
	const step = 0.1
	best := math.Inf(1)
	free := func(lat, lon, r float64) bool {
		for az := 0.0; az < 360; az += 30 {
			for _, d := range []float64{r / 3, r * 2 / 3, r} {
				a, o := offset(lat, lon, az, d)
				if h, in := k.rel.At(a, o); !in || h > 0 {
					return false
				}
			}
		}
		h, in := k.rel.At(lat, lon)
		return in && h == 0
	}
	if k.rel != nil {
		for i := -45; i <= 45; i++ {
			for j := -70; j <= 70; j++ {
				lat, lon := k.f.Lat+float64(i)*step, k.f.Lon+float64(j)*step
				d := k.f.Local(lat, lon).Len() / geo.Nm
				if d < best && d < 260 && free(lat, lon, 18) {
					best, k.blat, k.blon = d, lat, lon
				}
			}
		}
	}
	if math.IsInf(best, 1) {
		return errors.New(k.tr("Pas de mer assez proche de ce terrain pour un porte-avions. Choisis un autre terrain de départ ou retire le navire."))
	}
	w := k.q.Wind[0]
	hdg, run := w.Dir, 0.0
	for _, d := range []float64{0, 30, -30, 60, -60, 90, -90, 120, -120, 150, -150, 180} {
		h, r := geo.Norm360(w.Dir+d), 0.0
		for ; r < 40; r += 2 {
			a, o := offset(k.blat, k.blon, h, r+4)
			if v, in := k.rel.At(a, o); !in || v > 0 {
				break
			}
		}
		if r > run+8 {
			hdg, run = h, r
		}
	}
	speed := max(5, min(30, 27-w.Kt)) * geo.Kt
	k.group++
	k.unit++
	k.boat = k.unit
	k.bx, k.by = k.put(k.blat, k.blon)
	ea, eo := offset(k.blat, k.blon, hdg, run)
	ex, ey := k.put(ea, eo)
	k.bhdg = hdgTo(k.bx, k.by, ex, ey)
	call, ch := "CVN", k.q.BoatCh
	mhzT := 962 + float64(ch) - 1
	if ch > 63 {
		mhzT = 1151 + float64(ch) - 64
	}
	tasks := tl{wrapped(1, "ActivateBeacon", tb{"type": 4, "AA": false, "callsign": call, "modeChannel": "X", "channel": ch, "system": 3, "unitId": k.boat, "bearing": true, "frequency": mhzT * 1e6})}
	us := k.q.Boat != "KUZNECOW"
	if us {
		tasks = append(tasks, wrapped(2, "ActivateICLS", tb{"type": 131584, "channel": k.q.BoatIcls, "unitId": k.boat}))
	}
	if us && k.q.Boat != "LHA_Tarawa" {
		tasks = append(tasks, wrapped(3, "ActivateLink4", tb{"frequency": 336000000, "name": call, "unitId": k.boat}), wrapped(4, "ActivateACLS", tb{"name": call, "unitId": k.boat}))
	}
	pts := tl{mizPoint("Turning Point", "Turning Point", k.bx, k.by, 0, speed, tasks), mizPoint("Turning Point", "Turning Point", ex, ey, 0, speed, nil),
		mizPoint("Turning Point", "Turning Point", k.bx, k.by, 0, 15*geo.Kt, nil), mizPoint("Turning Point", "Turning Point", ex, ey, 0, speed, nil)}
	pts[0].(tb)["ETA_locked"] = true
	i := slices.IndexFunc(mizBoats, func(b mizShip) bool { return b.ID == k.q.Boat })
	name := mizBoats[i].Name
	k.ships[k.q.Side] = append(k.ships[k.q.Side], tb{"visible": false, "tasks": tb{}, "uncontrollable": false, "route": tb{"points": pts}, "groupId": k.group, "hidden": false, "x": k.bx, "y": k.by,
		"name": name, "start_time": 0, "units": tl{tb{"type": k.q.Boat, "transportable": tb{"randomTransportable": false}, "unitId": k.boat, "skill": "High", "x": k.bx, "y": k.by, "name": name,
			"heading": k.bhdg, "modulation": 0, "frequency": 127500000}}})
	if mizBoats[i].Kind != "" {
		k.note("%s : le module Supercarrier est nécessaire pour décoller du pont ou y apponter.", name)
	}
	t := fmt.Sprintf("%s, %.0f NM / %03.0f°, TACAN %dX", name, best, geo.Norm360(math.Round(k.f.Local(k.blat, k.blon).Hdg())), ch)
	if us {
		t += fmt.Sprintf(", ICLS %d", k.q.BoatIcls)
	}
	t += fmt.Sprintf(", BRC %03.0f°", geo.Norm360(math.Round(hdg-k.f.MagVar)))
	k.say("Porte-avions", t)
	k.say("Face au vent", fmt.Sprintf(k.tr("%.0f minutes, puis demi-tour"), run*geo.Nm/speed/60))
	if k.q.Start != "bateau" {
		k.wps = append(k.wps, mizWp{"CARRIER", k.blat, k.blon, 0})
	}
	return nil
}

func (k *mizMaker) support() {
	q := &k.q
	avoid := []float64{}
	if q.Foes > 0 {
		avoid = append(avoid, q.FoeAz)
	}
	if q.Awacs {
		az := k.open(k.f.Lat, k.f.Lon, 50, avoid...)
		typ, p := "E-3A", (*mizPlane)(nil)
		if q.Side == "red" {
			typ = "A-50"
		}
		p = k.t.Plane(typ)
		x, y := k.put(offset(k.f.Lat, k.f.Lon, az, 50))
		x2, y2 := k.put(offset(k.f.Lat, k.f.Lon, az+40, 50))
		k.group++
		tasks := tl{tb{"number": 1, "auto": true, "id": "AWACS", "enabled": true, "params": tb{}}}
		if p.Eplrs {
			tasks = append(tasks, wrapped(2, "EPLRS", tb{"value": true, "groupId": k.group}))
		}
		if q.Flow {
			tasks = append(tasks, wrapped(len(tasks)+1, "SetUnlimitedFuel", tb{"value": true}))
		}
		tasks = append(tasks, k.orbit(len(tasks)+1, 9144, 200))
		k.fly(mizFlight{name: q.named(mizAwacs[q.AwacsCall-1]), side: q.Side, task: "AWACS", skill: "High", p: p, call: q.AwacsCall, num: 1, calls: mizAwacs, n: 1, fuel: 100, mhz: 251, gid: k.group,
			at: [][3]float64{{x, y, 9144}}, hdg: hdgTo(x, y, x2, y2),
			pts: tl{mizPoint("Turning Point", "Turning Point", x, y, 9144, 200, tasks), mizPoint("Turning Point", "Turning Point", x2, y2, 9144, 200, nil)}})
		k.say("AWACS", mizAwacs[q.AwacsCall-1]+" ("+typ+")")
		avoid = append(avoid, az)
	}
	if q.Tanker != "" {
		p := k.t.Plane(q.Tanker)
		dist, lat, lon := 35.0, k.f.Lat, k.f.Lon
		if q.Start == "bateau" {
			lat, lon = k.blat, k.blon
		}
		az := k.open(lat, lon, dist+25, avoid...)
		h, _ := k.top(lat, lon, az, dist+25)
		alt := max(q.TankAlt*geo.Ft, h+600)
		a1, o1 := offset(lat, lon, az, dist-10)
		a2, o2 := offset(lat, lon, az, dist+20)
		x, y := k.put(a1, o1)
		x2, y2 := k.put(a2, o2)
		v := q.TankKt * geo.Kt * math.Sqrt(1.225/(1.225*math.Exp(-alt/9000))) // true airspeed
		k.group++
		k.unit++
		f := 1088 + float64(q.TankCh) - 1
		if q.TankCh > 63 {
			f = 1025 + float64(q.TankCh) - 64
		}
		tasks := tl{tb{"number": 1, "auto": true, "id": "Tanker", "enabled": true, "params": tb{}},
			wrapped(2, "ActivateBeacon", tb{"type": 4, "AA": false, "callsign": "TKR", "modeChannel": "Y", "channel": q.TankCh, "system": 5, "unitId": k.unit, "bearing": true, "frequency": f * 1e6})}
		if q.Flow { // the hard part: it stays airborne
			tasks = append(tasks, wrapped(3, "SetUnlimitedFuel", tb{"value": true}))
		}
		o := k.orbit(1, alt, v)
		call := 1 + slices.Index(mizTanks, q.Tanker)%3
		k.fly(mizFlight{name: mizTCall[call-1], side: q.Side, task: "Refueling", skill: "High", p: p, call: call, num: 1, calls: mizTCall, n: 1, fuel: 100, mhz: k.tankMhz, first: k.unit, gid: k.group,
			at: [][3]float64{{x, y, alt}}, hdg: hdgTo(x, y, x2, y2),
			pts: tl{mizPoint("Turning Point", "Turning Point", x, y, alt, v, append(tasks, renum(o, len(tasks)+1))), mizPoint("Turning Point", "Turning Point", x2, y2, alt, v, nil)}})
		k.say("Ravitailleur", fmt.Sprintf("%s 1-1 (%s), TACAN %dY, %.3f MHz, %.0f ft, %.0f kt, %.0f NM / %03.0f°", mizTCall[call-1], q.Tanker, q.TankCh, k.tankMhz, math.Round(alt/geo.Ft/100)*100, q.TankKt, dist, geo.Norm360(math.Round(az-k.f.MagVar))))
		k.wps = append(k.wps, mizWp{"TANKER", a1, o1, max(alt-300, 300)})
	}
}

func (k *mizMaker) orbit(n int, alt, v float64) tb {
	return tb{"number": n, "auto": false, "id": "Orbit", "enabled": true, "params": tb{"altitude": alt, "pattern": "Race-Track", "speed": v, "speedEdited": true}}
}

func (k *mizMaker) foes() {
	q := &k.q
	if q.Foes == 0 {
		return
	}
	p := k.t.Plane(q.Foe)
	side := other(q.Side)
	arms, gun, task := mizFoes[q.Foe], 100, "CAP"
	if !q.FoeArmed {
		arms, gun, task = nil, 0, "Nothing"
	}
	for i, left := 0, q.Foes; left > 0; i++ {
		n := min(left, 2)
		left -= n
		az := q.FoeAz + float64((i+1)/2*12)*float64(1-i%2*2)
		h, _ := k.top(k.f.Lat, k.f.Lon, az, q.FoeDist)
		alt := max(q.FoeAlt*geo.Ft, h+600)
		v := min(p.V/3.6*0.5, 240)
		la, lo := offset(k.f.Lat, k.f.Lon, az, q.FoeDist)
		x, y := k.put(la, lo)
		la2, lo2 := offset(la, lo, az+90, 15)
		if q.FoeCum {
			la2, lo2 = offset(k.f.Lat, k.f.Lon, az, 10)
		}
		x2, y2 := k.put(la2, lo2)
		var t1, t2 tl
		if q.FoeArmed {
			t1 = tl{tb{"number": 1, "auto": true, "key": "CAP", "id": "EngageTargets", "enabled": true, "params": tb{"targetTypes": tl{"Air"}, "priority": 0}}}
		} else {
			t1 = tl{wrapped(1, "Option", tb{"name": 0, "value": 4})} // does not shoot
		}
		if q.FoeCum {
			t2 = tl{k.orbit(1, alt, v)}
			t2[0].(tb)["params"].(tb)["pattern"] = "Circle"
		} else {
			t1 = append(t1, k.orbit(2, alt, v))
		}
		var at [][3]float64
		for j := range n {
			at = append(at, [3]float64{x - float64(j)*600, y + float64(j)*600, alt})
		}
		k.fly(mizFlight{name: q.named(fmt.Sprintf("Hostile %d", i+1)), side: side, task: task, skill: q.Skill, p: p, call: 1 + i%8, num: 9, calls: mizCalls, n: n, fuel: 100, arms: arms, gun: gun, mhz: p.Mhz,
			at: at, hdg: hdgTo(x, y, x2, y2), pts: tl{mizPoint("Turning Point", "Turning Point", x, y, alt, v, t1), mizPoint("Turning Point", "Turning Point", x2, y2, alt, v, t2)}})
	}
	how := "attendent dans leur secteur"
	if q.FoeCum {
		how = "volent vers le terrain"
	}
	arm := "armés"
	if !q.FoeArmed {
		arm = "sans armes, ne tirent pas"
	}
	k.say("Adversaires", fmt.Sprintf("%d × %s, %.0f NM / %03.0f°, %s, %s", q.Foes, q.Foe, q.FoeDist, geo.Norm360(math.Round(q.FoeAz-k.f.MagVar)), k.tr(arm), k.tr(how)))
}

func (k *mizMaker) zone(name string, lat, lon, r float64, c tl) {
	x, y := k.put(lat, lon)
	k.zones = append(k.zones, tb{"radius": r * geo.Nm, "zoneId": len(k.zones) + 1, "color": c, "properties": tb{}, "hidden": false, "x": x, "y": y, "name": name, "type": 0, "heading": 0})
}

func (k *mizMaker) areas() {
	q := &k.q
	if q.Range {
		// The flattest ground, on land, around the requested distance.
		best, bl, bo, bd := math.Inf(1), 0.0, 0.0, 0.0
		for az := 0.0; az < 360; az += 10 {
			if q.Strike != nil && math.Abs(geo.AngDiff(az, q.Strike.Az)) > 60 {
				continue
			}
			for _, d := range []float64{q.RangeDist - 3, q.RangeDist, q.RangeDist + 3} {
				la, lo := offset(k.f.Lat, k.f.Lon, az, d)
				lo1, hi1 := math.Inf(1), 0.0
				for i := -1; i <= 1; i++ {
					for j := -1; j <= 1; j++ {
						if h, in := k.rel.At(la+float64(i)*geo.ReliefStep, lo+float64(j)*geo.ReliefStep); in {
							lo1, hi1 = min(lo1, h), max(hi1, h)
						} else {
							lo1 = 0
						}
					}
				}
				near := slices.ContainsFunc(geo.Fields, func(f *geo.Airfield) bool { return f.Map == q.Map && f.Local(la, lo).Len() < 5*geo.Nm })
				if lo1 > 0 && !near && hi1-lo1+math.Abs(d-q.RangeDist)*20 < best {
					best, bl, bo, bd = hi1-lo1+math.Abs(d-q.RangeDist)*20, la, lo, az
				}
			}
		}
		if math.IsInf(best, 1) {
			q.Range = false
			k.note("Pas de terre assez plate à cette distance : champ de tir retiré.")
		} else {
			if q.Strike != nil {
				q.Strike.Lat, q.Strike.Lon, q.Strike.Done = bl, bo, true
			} else {
				k.zone("Range", bl, bo, 3, tl{1, 0.6, 0, 0.15})
			}
			side := other(q.Side)
			for i, typ := range []string{"Ural-375", "KAMAZ Truck", "GAZ-66", "Ural-375", "T-55", "T-55"} {
				la, lo := offset(bl, bo, float64(i)*60, 0.25)
				x, y := k.put(la, lo)
				g, u := k.ids()
				pt := mizPoint("Turning Point", "Off Road", x, y, 0, 0, tl{wrapped(1, "Option", tb{"name": 0, "value": 4})})
				pt["ETA_locked"] = true
				k.cars[side] = append(k.cars[side], tb{"visible": true, "tasks": tb{}, "uncontrollable": false, "task": "Ground Nothing", "taskSelected": true, "route": tb{"spans": tb{}, "points": tl{pt}},
					"groupId": g, "hidden": false, "x": x, "y": y, "name": q.named(fmt.Sprintf("Target %d", i+1)), "start_time": 0,
					"units": tl{tb{"skill": "Average", "coldAtStart": false, "type": typ, "unitId": u, "x": x, "y": y, "name": q.named(fmt.Sprintf("Target %d", i+1)) + "-1", "heading": 0, "playerCanDrive": false}}})
			}
			label, wp := "Champ de tir", "RANGE"
			if q.Strike != nil {
				label, wp = "Colonne ennemie", "TARGET"
			}
			k.say(label, fmt.Sprintf(k.tr("%.0f NM au %03.0f°, 6 cibles, rayon 3 NM"), k.f.Local(bl, bo).Len()/geo.Nm, geo.Norm360(math.Round(bd-k.f.MagVar))))
			k.wps = append(k.wps, mizWp{wp, bl, bo, 0})
		}
	}
	if q.NoFly {
		if q.NfAz < 0 {
			q.NfAz = geo.Norm360(k.f.Course + 90)
		}
		la, lo := offset(k.f.Lat, k.f.Lon, q.NfAz, q.NfDist)
		n := "No fly Alpha"
		if q.NfTop > 0 {
			n += fmt.Sprintf(" below %.0f ft", q.NfTop)
		}
		k.zone(n, la, lo, q.NfRad, tl{1, 0, 0, 0.15})
		t := fmt.Sprintf("Alpha, %.0f NM / %03.0f°, %.0f NM", q.NfDist, geo.Norm360(math.Round(q.NfAz-k.f.MagVar)), q.NfRad)
		if q.NfTop > 0 {
			t += fmt.Sprintf(", < %.0f ft", q.NfTop)
		}
		k.say("Zone interdite", t)
	}
}

// traffic adds the AI aircraft.
func (k *mizMaker) traffic() {
	q := &k.q
	types := mizKinds[q.Kind]
	seq := 0
	next := func() (*mizPlane, int, int) {
		p := k.t.Plane(types[seq%len(types)])
		c := 1 + seq%8
		if c == q.Call {
			seq++
			c = 1 + seq%8
		}
		n := 2 + seq/8
		seq++
		return p, c, n
	}
	cruise := func(p *mizPlane, h float64) (alt, v float64) {
		alt, v = 3000, min(p.V/3.6*0.65, 220)
		if p.Helo || p.V < 750 && q.Kind == "ancien" {
			alt = 1000
		}
		return max(alt, h+500), v
	}
	// Where departures go: the three nearest airfields beyond 25 NM.
	type goal struct {
		g *mizField
		f *geo.Airfield
		d float64
	}
	var goals []goal
	for n, g := range k.m.Air {
		f := geo.FieldNamed(q.Map, n)
		if d := math.Hypot(g.X-k.g.X, g.Y-k.g.Y); f != nil && d > 25*geo.Nm && len(g.P) >= 6 {
			goals = append(goals, goal{g, f, d})
		}
	}
	sort.Slice(goals, func(i, j int) bool { return goals[i].d < goals[j].d })
	if goals = goals[:min(3, len(goals))]; !q.Flow {
		goals = goals[:min(1, len(goals))]
	}
	full, taken := false, []int(nil)
	for i := range q.Arr {
		p, c, n := next()
		az := k.open(k.f.Lat, k.f.Lon, 35) + []float64{0, 35, -35, 70, -70}[i%5]
		h, _ := k.top(k.f.Lat, k.f.Lon, az, 35)
		alt, v := cruise(p, h)
		la, lo := offset(k.f.Lat, k.f.Lon, az, 35)
		x, y := k.put(la, lo)
		k.fly(mizFlight{name: fmt.Sprintf("Arrival %d", i+1), side: q.Side, task: "Nothing", skill: "High", p: p, call: c, num: n, calls: mizCalls, n: 1, fuel: 60, mhz: p.Mhz, delay: float64(i) * q.Every * 60,
			at: [][3]float64{{x, y, alt}}, hdg: hdgTo(x, y, k.g.X, k.g.Y), pts: tl{mizPoint("Turning Point", "Turning Point", x, y, alt, v, nil), landing(k.g, k.f.ElevFt*geo.Ft)}})
	}
	for i := range q.Dep + q.Loc {
		p, c, n := next()
		s := k.spots(k.g, p, 1)
		for try := 1; s == nil && try < len(types); try++ { // too big for this airfield
			p, c, n = next()
			s = k.spots(k.g, p, 1)
		}
		if s == nil && len(taken) > 0 { // continuous traffic: spots are reused once free
			for _, n := range taken {
				delete(k.used[k.g.ID], n)
			}
			taken = nil
			s = k.spots(k.g, p, 1)
		}
		if s == nil {
			full = true
			break
		}
		if q.Flow {
			taken = append(taken, s[0].Idx)
		}
		name, el := fmt.Sprintf("Departure %d", i+1), k.f.ElevFt*geo.Ft
		start := mizPoint("TakeOffParkingHot", "From Parking Area Hot", s[0].X, s[0].Y, el, 138.88888888889, nil)
		start["airdromeId"] = k.g.ID
		pts := tl{start}
		if i < q.Dep && len(goals) > 0 {
			to := goals[i%len(goals)]
			dest, destF, bd := to.g, to.f, to.d
			h, _ := k.top(k.f.Lat, k.f.Lon, k.f.Local(destF.Lat, destF.Lon).Hdg(), bd/geo.Nm)
			alt, v := cruise(p, h)
			la, lo := (k.f.Lat+destF.Lat)/2, (k.f.Lon+destF.Lon)/2
			x, y := k.put(la, lo)
			pts = append(pts, mizPoint("Turning Point", "Turning Point", x, y, alt, v, nil), landing(dest, destF.ElevFt*geo.Ft))
		} else {
			name = fmt.Sprintf("Local %d", i+1-q.Dep)
			az := k.open(k.f.Lat, k.f.Lon, 12)
			h, _ := k.top(k.f.Lat, k.f.Lon, az, 12)
			alt, v := cruise(p, h)
			alt = max(h+500, min(alt, 1500))
			for _, d := range []float64{-25, 25} {
				la, lo := offset(k.f.Lat, k.f.Lon, az+d, 12)
				x, y := k.put(la, lo)
				pts = append(pts, mizPoint("Turning Point", "Turning Point", x, y, alt, v*0.8, nil))
			}
			pts = append(pts, landing(k.g, el))
		}
		k.fly(mizFlight{name: name, side: q.Side, task: "Nothing", skill: "High", p: p, call: c, num: n, calls: mizCalls, n: 1, fuel: 60, mhz: p.Mhz, delay: (float64(i) + 0.5) * q.Every * 60,
			at: [][3]float64{{s[0].X, s[0].Y, el}}, park: s, pts: pts})
	}
	if full {
		k.note("Plus de place de parking à %s : une partie des départs IA est retirée.", k.f.Name)
	}
	if q.Arr+q.Dep+q.Loc > 0 && !q.Flow {
		k.say("Trafic", fmt.Sprintf(k.tr("arrivées %d, départs %d, vols locaux %d, un toutes les %.0f minutes"), q.Arr, q.Dep, q.Loc, q.Every))
	}
}

// flow prepares the continuous traffic: a pool of flights in a mission script that
// makes them depart and arrive endlessly.
func (k *mizMaker) flow() {
	q := &k.q
	q.Arr, q.Dep, q.Loc = 10, 8, 2
	air, copter := k.air, k.copter
	k.air, k.copter = map[string]tl{}, map[string]tl{}
	k.traffic()
	pool := tb{"arr": tl{}, "dep": tl{}, "loc": tl{}}
	for cat, l := range map[string]tl{"AIRPLANE": k.air[q.Side], "HELICOPTER": k.copter[q.Side]} {
		for _, x := range l {
			g := x.(tb)
			kind := map[byte]string{'A': "arr", 'D': "dep", 'L': "loc"}[g["name"].(string)[0]]
			g["route"].(tb)["points"].(tl)[0].(tb)["ETA"] = 0
			g["name"] = map[string]string{"arr": "Arrival", "dep": "Departure", "loc": "Local"}[kind]
			pool[kind] = append(pool[kind].(tl), tb{"cat": cat, "country": map[string]int{"blue": 80, "red": 81}[q.Side], "data": g})
		}
	}
	k.air, k.copter = air, copter
	k.script = fmt.Sprintf("local every, most = %d, %d\n%s%s", int(q.Every*60), q.Most, "local "+luaFile("pool", pool), assets.TrafficLua)
	k.say("Trafic", fmt.Sprintf(k.tr("continu, un mouvement toutes les %.0f minutes, %d avions au plus"), q.Every, q.Most))
}
