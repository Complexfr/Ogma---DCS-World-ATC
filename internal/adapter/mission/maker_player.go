package mission

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// mixed is a Lua table with both integer and named keys, like callsigns.
type mixed struct {
	s tb
	n map[int]any
}

// ---- Radios ----------------------------------------------------------------

func band(f float64) int {
	switch {
	case f >= 30 && f < 88:
		return 1
	case f >= 100 && f < 156:
		return 2
	case f >= 225 && f < 400:
		return 3
	}
	return 0
}

type mizChan struct {
	name string // in English, shown in the editor and the briefing
	f    []float64
}

// channels lists Ogma's stations, in channel order.
func (k *mizMaker) channels() []mizChan {
	n := k.f.Name
	l := []mizChan{{n + " Ground", k.f.Freqs(station.Ground)}, {n + " Tower", k.f.Freqs(station.Tower)}, {n + " Approach", k.f.Freqs(station.Approach)}}
	z := geo.ZoneOf[k.f]
	if z != nil && !z.Old {
		l = append(l, mizChan{z.Civ, z.FreqC})
		if z.Mil != "" {
			l = append(l, mizChan{z.Mil, z.FreqM})
		}
	}
	s := geo.SideFreqs[k.q.Map]
	add := func(ok bool, name, svc string) {
		if ok && len(s[svc]) > 0 {
			l = append(l, mizChan{name, s[svc]})
		}
	}
	add(k.q.Awacs, mizAwacs[k.q.AwacsCall-1], station.Awacs)
	if k.q.Tanker != "" {
		l = append(l, mizChan{"Tanker (DCS)", []float64{k.tankMhz}})
	}
	add(k.boat != 0, "Marshal", station.Marshal)
	add(k.boat != 0, "Carrier Tower", station.Boat)
	add(k.boat != 0, "Carrier Approach", station.BoatApp)
	add(k.q.Range, "Range Control", station.Range)
	if k.to != k.f {
		n = k.to.Name
		l = append(l, mizChan{n + " Approach", k.to.Freqs(station.Approach)}, mizChan{n + " Tower", k.to.Freqs(station.Tower)}, mizChan{n + " Ground", k.to.Freqs(station.Ground)})
	}
	return l
}

// radios fills the aircraft's preset channels, each radio within its bands.
// Without this, it keeps the DCS ones.
func (k *mizMaker) radios(pl *mizPlane, l []mizChan) (tb, map[string]string) {
	where := map[string]string{}
	out := map[int]any{}
	for i := 1; i <= 4; i++ {
		def := pl.Radio[strconv.Itoa(i)]
		if len(def) == 0 {
			continue
		}
		var bands [4]bool
		for _, f := range def {
			bands[band(f)] = true
		}
		ch, mod, names := map[int]any{}, map[int]any{}, map[int]any{}
		for j, f := range def {
			ch[j+1], mod[j+1], names[j+1] = f, 0, ""
			if band(f) == 1 {
				mod[j+1] = 1
			}
		}
		j := 0
		for _, c := range l {
			pick := 0.0
			for _, b := range []int{3, 2, 1} {
				for _, f := range c.f {
					if pick == 0 && bands[b] && band(f) == b && (b != 2 || f >= 118 && f < 150) {
						pick = f
					}
				}
			}
			if pick == 0 || j >= len(def) {
				continue
			}
			j++
			ch[j], names[j], mod[j] = pick, c.name, 0
			if band(pick) == 1 {
				mod[j] = 1
			}
			if where[c.name] == "" {
				where[c.name] = fmt.Sprintf("radio %d, %s %d", i, k.tr("canal"), j)
			}
		}
		out[i] = tb{"channels": ch, "modulations": mod, "channelsNames": names}
	}
	if len(out) == 0 {
		return nil, where
	}
	return tb{"r": out}, where
}

// ---- Contents --------------------------------------------------------------

func (k *mizMaker) check() error {
	q := &k.q
	bad := func(s string, a ...any) error { return errors.New(fmt.Sprintf(k.tr(s), a...)) }
	if q.Map == "Irak" {
		return bad("Irak : les numéros de parking de cette carte ne sont publiés nulle part, la mission serait fausse.")
	}
	if k.m = k.t.Maps[q.Map]; k.m == nil {
		return bad("Carte inconnue.")
	}
	k.rel = geo.Reliefs[q.Map]
	if q.To == "" {
		q.To = q.From
	}
	k.f, k.to = geo.FieldNamed(q.Map, q.From), geo.FieldNamed(q.Map, q.To)
	k.g, k.gto = k.m.Air[q.From], k.m.Air[q.To]
	if k.f == nil || k.to == nil || k.g == nil || k.gto == nil {
		return bad("Terrain inconnu.")
	}
	if k.pl = k.t.Plane(q.Plane); k.pl == nil || !k.pl.Fly {
		return bad("Avion inconnu.")
	}
	if q.Side != "red" {
		q.Side = "blue"
	}
	if !slices.Contains(mizStarts, q.Start) {
		q.Start = "froid"
	}
	q.Seats = InRange(q.Seats, 1, 8, 1)
	q.Host = q.Host || q.Seats > 1
	k.seats = []*mizPlane{k.pl}
	for i := 1; i < q.Seats; i++ {
		p := k.pl
		if i <= len(q.Mates) && q.Mates[i-1] != "" {
			if p = k.t.Plane(q.Mates[i-1]); p == nil || !p.Fly {
				return bad("Avion inconnu.")
			}
		}
		k.seats = append(k.seats, p)
	}
	q.Fuel = InRange(q.Fuel, 10, 100, 100)
	q.Alt = InRange(q.Alt, 500, 45000, 10000)
	q.Dist = InRange(q.Dist, 5, 80, 20)
	q.Call, q.CallN = InRange(q.Call, 1, 8, 4), InRange(q.CallN, 1, 9, 1)
	q.AwacsCall = InRange(q.AwacsCall, 1, 5, 2)
	q.Arr, q.Dep, q.Loc = max(0, min(q.Arr, 12)), max(0, min(q.Dep, 12)), max(0, min(q.Loc, 6))
	q.Every, q.Most = InRange(q.Every, 1, 60, 5), InRange(q.Most, 2, 20, 8)
	if mizKinds[q.Kind] == nil {
		q.Kind = "mixte"
	}
	q.Foes = max(0, min(q.Foes, 8))
	if mizFoes[q.Foe] == nil {
		q.Foe = "MiG-29S"
	}
	if !slices.Contains(MizSkills, q.Skill) {
		q.Skill = "Good"
	}
	q.FoeDist, q.FoeAlt = InRange(q.FoeDist, 15, 150, 60), InRange(q.FoeAlt, 1000, 45000, 20000)
	if q.Tanker != "" && !slices.Contains(mizTanks, q.Tanker) {
		q.Tanker = "KC-135"
	}
	q.TankAlt, q.TankKt = InRange(q.TankAlt, 3000, 32000, 20000), InRange(q.TankKt, 180, 330, 280)
	q.TankCh, q.BoatCh, q.BoatIcls = InRange(q.TankCh, 1, 126, 25), InRange(q.BoatCh, 1, 126, 74), InRange(q.BoatIcls, 1, 20, 11)
	if q.Boat != "" && !slices.ContainsFunc(mizBoats, func(b mizShip) bool { return b.ID == q.Boat }) {
		q.Boat = "Stennis"
	}
	if q.Start == "bateau" && q.Boat == "" {
		return bad("Choisis un porte-avions pour en décoller.")
	}
	q.RangeDist = InRange(q.RangeDist, 8, 60, 20)
	q.NfDist, q.NfRad, q.NfTop = InRange(q.NfDist, 5, 80, 20), InRange(q.NfRad, 1, 15, 4), max(0, min(q.NfTop, 60000))
	q.Vis, q.FogVis, q.FogTop = InRange(q.Vis, 1, 80, 80), InRange(q.FogVis, 100, 6000, 1500), InRange(q.FogTop, 100, 3000, 600)
	q.QNH = InRange(q.QNH, 950, 1050, 1013.25)
	q.Temp = max(-40, min(q.Temp, 50))
	q.Turb = max(0, min(q.Turb, 60))
	for i := range q.Wind {
		q.Wind[i].Kt, q.Wind[i].Dir = max(0, min(q.Wind[i].Kt, 100)), geo.Norm360(q.Wind[i].Dir)
	}
	q.Base = max(0, min(q.Base, 18000))
	if len([]rune(q.Name)) > 40 {
		q.Name = string([]rune(q.Name)[:40])
	}
	for _, v := range []*float64{&q.Az, &q.FoeAz, &q.NfAz} {
		if *v < 0 || *v > 360 {
			*v = -1 // left to Ogma
		}
	}
	return nil
}

// players places the players' aircraft.
func (k *mizMaker) players() error {
	q := &k.q
	skill := "Client"
	if !q.Host {
		skill = "Player"
	}
	ch := k.channels()
	el := k.f.ElevFt * geo.Ft
	var where map[string]string
	for g, i := 0, 0; i < len(k.seats); g++ {
		// One flight: up to four aircraft of the same type.
		pl, n := k.seats[i], 1
		for n < 4 && i+n < len(k.seats) && k.seats[i+n] == pl {
			n++
		}
		start := q.Start
		if start == "bateau" && i > 0 && !reDeck.MatchString(pl.ID) {
			start = "froid"
			k.note("%s ne se pose pas sur un porte-avions : il part du parking de %s.", traffic.PlaneName(pl.ID), k.f.Name)
		}
		i += n
		radio, w := k.radios(pl, ch)
		if where == nil {
			where = w
		}
		v := min(pl.V/3.6*0.6, 230)
		lat0, lon0 := k.f.Lat, k.f.Lon
		if start == "bateau" {
			lat0, lon0 = k.blat, k.blon
		}
		f := mizFlight{side: q.Side, task: "Nothing", skill: skill, p: pl, call: q.Call, num: 1 + (q.CallN-1+g)%9, calls: mizCalls,
			n: n, fuel: q.Fuel, gun: 100, mhz: pl.Mhz, radio: radio}
		f.name = fmt.Sprintf("%s %d", mizCalls[q.Call-1], f.num)
		if n == 1 {
			k.who = append(k.who, fmt.Sprintf("%s-1 (%s)", f.name, traffic.PlaneName(pl.ID)))
		} else {
			k.who = append(k.who, fmt.Sprintf("%s-1 … %d (%s)", f.name, n, traffic.PlaneName(pl.ID)))
		}
		var p0 tb
		switch start {
		case "froid", "chaud":
			if f.park = k.spots(k.g, pl, n); f.park == nil {
				return fmt.Errorf(k.tr("%s n'a pas assez de places pour cet avion : demande moins de joueurs, un départ sur la piste ou un autre terrain."), k.f.Name)
			}
			t := [2]string{"TakeOffParking", "From Parking Area"}
			if start == "chaud" {
				t = [2]string{"TakeOffParkingHot", "From Parking Area Hot"}
			}
			for _, s := range f.park {
				f.at = append(f.at, [3]float64{s.X, s.Y, el})
			}
			p0 = mizPoint(t[0], t[1], f.at[0][0], f.at[0][1], el, 138.88888888889, nil)
			p0["airdromeId"] = k.g.ID
		case "piste":
			f.at = [][3]float64{{k.g.X, k.g.Y, el}}
			p0 = mizPoint("TakeOff", "From Runway", k.g.X, k.g.Y, el, 138.88888888889, nil)
			p0["airdromeId"] = k.g.ID
		case "bateau":
			f.at, f.ship, f.hdg = [][3]float64{{k.bx, k.by, 0}}, k.boat, k.bhdg
			p0 = mizPoint("TakeOffParking", "From Parking Area", k.bx, k.by, 0, 138.88888888889, nil)
			p0["linkUnit"], p0["helipadId"] = k.boat, k.boat
		case "vol":
			az := q.Az
			if az < 0 {
				az = k.open(k.f.Lat, k.f.Lon, q.Dist)
			}
			h, _ := k.top(k.f.Lat, k.f.Lon, az, q.Dist)
			alt := max(q.Alt*geo.Ft, h+300)
			lat0, lon0 = offset(k.f.Lat, k.f.Lon, az+float64(g)*6, q.Dist)
			x, y := k.put(lat0, lon0)
			f.hdg = hdgTo(x, y, k.g.X, k.g.Y)
			for i := range n {
				f.at = append(f.at, [3]float64{x - float64(i)*150, y + float64(i)*150, alt})
			}
			p0 = mizPoint("Turning Point", "Turning Point", x, y, alt, v, nil)
			if g == 0 {
				k.say("Départ en vol", fmt.Sprintf("%.0f NM / %03.0f°, %.0f ft", q.Dist, geo.Norm360(math.Round(az-k.f.MagVar)), math.Round(alt/geo.Ft/100)*100))
			}
		}
		f.pts = tl{p0}
		la, lo := lat0, lon0
		leg := func(w mizWp) {
			d := k.f.Local(w.lat, w.lon).Sub(k.f.Local(la, lo))
			h, _ := k.top(la, lo, d.Hdg(), d.Len()/geo.Nm)
			alt := w.alt
			if alt == 0 {
				alt = max(q.Alt*geo.Ft, h+300)
			}
			x, y := k.put(w.lat, w.lon)
			p := mizPoint("Turning Point", "Turning Point", x, y, alt, v, nil)
			p["name"] = w.name
			f.pts = append(f.pts, p)
			la, lo = w.lat, w.lon
		}
		for _, w := range k.wps {
			leg(w)
		}
		if k.to != k.f && len(k.wps) == 0 {
			leg(mizWp{"MID", (la + k.to.Lat) / 2, (lo + k.to.Lon) / 2, 0})
		}
		f.pts = append(f.pts, landing(k.gto, k.to.ElevFt*geo.Ft))
		k.fly(f)
	}
	if q.Host {
		k.brief = append(k.brief, [2]string{"", ""})
		k.say("Places", strings.Join(k.who, ", "))
	}
	k.brief = append(k.brief, [2]string{"", ""})
	for _, c := range ch {
		var l []string
		for _, f := range c.f {
			l = append(l, fmt.Sprintf("%.3f", f))
		}
		t := strings.Join(l, " / ")
		if w := where[c.name]; w != "" {
			t += " (" + w + ")"
		}
		k.brief = append(k.brief, [2]string{c.name, t})
	}
	return nil
}

func (k *mizMaker) weather() (tb, error) {
	q := &k.q
	wind := tb{}
	for i, n := range []string{"atGround", "at2000", "at8000"} {
		wind[n] = tb{"speed": math.Round(q.Wind[i].Kt*geo.Kt*100) / 100, "dir": geo.Norm360(q.Wind[i].Dir + 180)}
	}
	clouds := tb{"thickness": 200, "density": 0, "base": 300, "iprecptns": 0}
	sky := k.tr("Ciel clair")
	if q.Cloud != "" {
		i := slices.IndexFunc(k.t.Clouds, func(c [5]any) bool { return c[0] == q.Cloud })
		if i < 0 {
			return nil, errors.New(k.tr("Nuages inconnus."))
		}
		c := k.t.Clouds[i]
		b := max(c[3].(float64), min(c[4].(float64), q.Base*geo.Ft))
		clouds["preset"], clouds["base"] = q.Cloud, math.Round(b)
		sky = fmt.Sprintf("%s, base %.0f ft", c[1], math.Round(b/geo.Ft/100)*100)
	}
	w := tb{"atmosphere_type": 0, "type_weather": 0, "modifiedTime": false, "name": "Ogma", "wind": wind, "clouds": clouds, "season": tb{"temperature": q.Temp}, "qnh": math.Round(q.QNH*0.750062*1000) / 1000,
		"cyclones": tb{}, "enable_dust": false, "dust_density": 0, "enable_fog": q.Fog, "fog": tb{"visibility": 0, "thickness": 0}, "visibility": tb{"distance": q.Vis * 1000},
		"groundTurbulence": q.Turb, "halo": tb{"preset": "auto"}}
	vis := fmt.Sprintf("%.0f km", q.Vis)
	if q.Fog {
		w["fog"] = tb{"visibility": q.FogVis, "thickness": math.Round(q.FogTop * geo.Ft)}
		vis = fmt.Sprintf(k.tr("%.0f m dans le brouillard, jusqu'à %.0f ft"), q.FogVis, q.FogTop)
	}
	k.say("Météo", sky)
	k.say("Visibilité", vis)
	// Wind as a magnetic heading, as on the radio.
	d := geo.Norm360(math.Round((q.Wind[0].Dir-k.f.MagVar)/10) * 10)
	if d == 0 {
		d = 360
	}
	k.say("Vent", fmt.Sprintf("%03.0f° / %.0f kt", d, q.Wind[0].Kt))
	k.say("Température et QNH", fmt.Sprintf("%.0f °C, %.0f hPa / %.2f inHg", q.Temp, q.QNH, q.QNH*0.02953))
	return w, nil
}
