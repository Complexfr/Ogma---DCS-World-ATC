package mission

import (
	"fmt"
	"math"
	"sort"
	"strconv"

	"ogma/internal/domain/geo"
)

// ---- Building --------------------------------------------------------------

type mizMaker struct {
	q            Ask
	t            *mizTables
	m            *mizMap
	f, to        *geo.Airfield
	g, gto       *mizField
	pl           *mizPlane
	seats        []*mizPlane // each player's aircraft
	script       string      // continuous traffic
	pads         int         // spots taken on the deck
	who          []string    // callsign and aircraft of each slot, for the briefing
	rel          *geo.ReliefMap
	unit, group  int
	air, copter  map[string]tl // per side
	ships, cars  map[string]tl
	zones        tl
	used         map[int]map[int]bool
	notes        []string
	brief        [][2]string
	tr           func(string) string
	boat         int // unitId
	bx, by, bhdg float64
	blat, blon   float64
	wps          []mizWp // points to overfly, before arrival
	tankMhz      float64
}

type mizWp struct {
	name     string
	lat, lon float64
	alt      float64 // metres, 0: cruise altitude
}

func InRange[T int | float64](v, a, b, def T) T {
	if v == 0 {
		return def
	}
	return max(a, min(b, v))
}

// offset returns the point dist miles away in true direction az.
func offset(lat, lon, az, dist float64) (float64, float64) {
	d := dist / 60
	la := lat + d*math.Cos(az*geo.Rad)
	return la, lon + d*math.Sin(az*geo.Rad)/math.Cos((lat+la)/2*geo.Rad)
}

// top is the highest terrain along a line, in metres. in: inside the map.
func (k *mizMaker) top(lat, lon, az, dist float64) (h float64, in bool) {
	if k.rel == nil {
		return 0, true
	}
	for d := 0.0; d <= dist; d += 2.5 {
		a, o := offset(lat, lon, az, d)
		v, ok := k.rel.At(a, o)
		if !ok {
			return h, false
		}
		h = max(h, v*geo.Ft)
	}
	return h, true
}

// open finds the clearest direction around a point, away from avoid.
func (k *mizMaker) open(lat, lon, dist float64, avoid ...float64) float64 {
	best, score := 0.0, math.Inf(1)
	for az := 0.0; az < 360; az += 15 {
		h, in := k.top(lat, lon, az, dist)
		if !in {
			h += 1e5
		}
		for _, x := range avoid {
			h += 2000 * math.Max(0, 1-math.Abs(geo.AngDiff(az, x))/70)
		}
		if h < score {
			best, score = az, h
		}
	}
	return best
}

func (k *mizMaker) ids() (g, u int) { k.group++; k.unit++; return k.group, k.unit }

func (k *mizMaker) note(s string, a ...any) { k.notes = append(k.notes, fmt.Sprintf(k.tr(s), a...)) }

func other(side string) string {
	if side == "red" {
		return "blue"
	}
	return "red"
}

// spots takes n free spots, large enough, close together.
func (k *mizMaker) spots(g *mizField, p *mizPlane, n int) []mizSpot {
	busy := k.used[g.ID]
	if busy == nil {
		busy = map[int]bool{}
		k.used[g.ID] = busy
	}
	var l []mizSpot
	for _, s := range g.P {
		want := 1
		if p.Helo {
			want = 2
		}
		if busy[s.Idx] || s.Kind&want == 0 {
			continue
		}
		if s.W == 0 || s.L == 0 {
			if p.W > 16 {
				continue // unknown size: small aircraft only
			}
		} else if s.W < p.W || s.L < p.L || s.H > 0 && s.H < p.Z {
			continue
		}
		l = append(l, s)
	}
	// Open-air spots and the tightest fits first, to keep the large ones.
	rank := func(s mizSpot) float64 { return float64(s.Kind&4)*100 + math.Floor(s.W/10) }
	sort.SliceStable(l, func(i, j int) bool { return rank(l[i]) < rank(l[j]) })
	if len(l) > n {
		o := l[0]
		sort.SliceStable(l, func(i, j int) bool {
			a, b := l[i], l[j]
			return math.Hypot(a.X-o.X, a.Y-o.Y)+rank(a)*30 < math.Hypot(b.X-o.X, b.Y-o.Y)+rank(b)*30
		})
		l = l[:n]
	}
	if len(l) < n {
		return nil
	}
	for _, s := range l {
		busy[s.Idx] = true
	}
	return l
}

func wrapped(n int, id string, p tb) tb {
	return tb{"number": n, "auto": false, "id": "WrappedAction", "enabled": true, "params": tb{"action": tb{"id": id, "params": p}}}
}

// point writes a route waypoint.
func mizPoint(typ, action string, x, y, alt, speed float64, tasks tl) tb {
	if tasks == nil {
		tasks = tl{}
	}
	return tb{"alt": alt, "alt_type": "BARO", "type": typ, "action": action, "x": x, "y": y, "speed": speed, "speed_locked": true, "ETA": 0, "ETA_locked": false,
		"formation_template": "", "properties": tb{"addopt": tb{}}, "task": tb{"id": "ComboTask", "params": tb{"tasks": tasks}}}
}

func landing(g *mizField, elev float64) tb {
	p := mizPoint("Land", "Landing", g.X, g.Y, elev, 138.88888888889, nil)
	p["airdromeId"] = g.ID
	return p
}

type mizFlight struct {
	name, side, task, skill string
	p                       *mizPlane
	call, num               int
	calls                   []string
	n                       int
	pts                     tl
	at                      [][3]float64 // x, y, altitude of each aircraft
	hdg                     float64      // radians
	park                    []mizSpot
	ship                    int
	fuel                    float64
	arms                    map[int]string
	gun                     int
	mhz                     float64
	delay                   float64
	radio                   tb
	first                   int // first reserved unitId, otherwise 0
	gid                     int
}

func (k *mizMaker) fly(f mizFlight) {
	if f.gid == 0 {
		k.group++
		f.gid = k.group
	}
	p0 := f.pts[0].(tb)
	p0["ETA"], p0["ETA_locked"] = f.delay, true
	var units tl
	for i := range f.n {
		id := f.first
		if id == 0 || i > 0 {
			k.unit++
			id = k.unit
		}
		at := f.at[min(i, len(f.at)-1)]
		pyl := map[int]any{}
		for n, c := range f.arms {
			pyl[n] = tb{"CLSID": c}
		}
		u := tb{"alt": at[2], "alt_type": "BARO", "livery_id": "default", "skill": f.skill, "speed": p0["speed"], "type": f.p.ID, "unitId": id,
			"psi": -f.hdg, "heading": f.hdg, "onboard_num": fmt.Sprintf("%03d", id%1000), "x": at[0], "y": at[1], "name": fmt.Sprintf("%s-%d", f.name, i+1),
			"payload":  tb{"pylons": pyl, "fuel": math.Round(f.p.Fuel * f.fuel / 100), "flare": f.p.Flare, "chaff": f.p.Chaff, "gun": f.gun},
			"callsign": mixed{tb{"name": fmt.Sprintf("%s%d%d", f.calls[f.call-1], f.num, i+1)}, map[int]any{1: f.call, 2: f.num, 3: i + 1}}}
		if len(f.p.Prop) > 0 {
			o := tb{}
			for a, b := range f.p.Prop {
				o[a] = b
			}
			u["AddPropAircraft"] = o
		}
		if f.radio != nil {
			u["Radio"] = f.radio["r"]
		}
		if f.park != nil {
			u["parking"], u["parking_id"] = strconv.Itoa(f.park[i].Idx), f.park[i].Name
		} else if f.ship != 0 {
			k.pads++
			u["parking"], u["parking_id"] = strconv.Itoa(k.pads), strconv.Itoa(k.pads)
		}
		units = append(units, u)
	}
	at := f.at[0]
	g := tb{"modulation": 0, "tasks": tb{}, "task": f.task, "uncontrolled": false, "uncontrollable": false, "dynSpawnTemplate": false, "radioSet": f.radio == nil,
		"groupId": f.gid, "hidden": false, "x": at[0], "y": at[1], "name": f.name, "communication": true, "start_time": f.delay, "frequency": f.mhz,
		"route": tb{"points": f.pts}, "units": units}
	if f.p.Helo {
		k.copter[f.side] = append(k.copter[f.side], g)
	} else {
		k.air[f.side] = append(k.air[f.side], g)
	}
}

func (k *mizMaker) put(lat, lon float64) (float64, float64) { return k.m.project(lat, lon) }

func hdgTo(x1, y1, x2, y2 float64) float64 {
	return math.Mod(math.Atan2(y2-y1, x2-x1)+2*math.Pi, 2*math.Pi)
}

func (k *mizMaker) say(label, text string) { k.brief = append(k.brief, [2]string{k.tr(label), text}) }

func renum(t tb, n int) tb { t["number"] = n; return t }
