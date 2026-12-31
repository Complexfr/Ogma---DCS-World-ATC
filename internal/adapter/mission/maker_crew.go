package mission

import (
	"fmt"
	"math"
	"strings"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/traffic"
)

// crew is one flight of players: up to four aircraft of the same type.
type crew struct {
	f        mizFlight
	rank     int // 0 for the first flight
	start    string
	cruise   float64 // m/s
	lat, lon float64 // last point of its route
}

// players places the players' aircraft.
func (k *mizMaker) players() error {
	q := &k.q
	ch := k.channels()
	var where map[string]string // channels of the first flight, for the briefing
	for g, i := 0, 0; i < len(k.seats); g++ {
		pl, n := k.seats[i], 1
		for n < 4 && i+n < len(k.seats) && k.seats[i+n] == pl {
			n++
		}
		c := crew{rank: g, start: q.Start}
		if c.start == "bateau" && i > 0 && !reDeck.MatchString(pl.ID) {
			c.start = "froid"
			k.note("%s ne se pose pas sur un porte-avions : il part du parking de %s.", traffic.PlaneName(pl.ID), k.f.Name)
		}
		i += n
		radio, w := k.radios(pl, ch)
		if where == nil {
			where = w
		}
		k.enlist(&c, pl, n, radio)
		if err := k.depart(&c); err != nil {
			return err
		}
		k.route(&c)
		k.fly(c.f)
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

// enlist prepares a flight of n aircraft, with its callsign.
func (k *mizMaker) enlist(c *crew, pl *mizPlane, n int, radio tb) {
	q, skill := &k.q, "Client"
	if !q.Host {
		skill = "Player"
	}
	c.cruise = min(pl.V/3.6*0.6, 230)
	c.lat, c.lon = k.f.Lat, k.f.Lon
	if c.start == "bateau" {
		c.lat, c.lon = k.blat, k.blon
	}
	c.f = mizFlight{side: q.Side, task: "Nothing", skill: skill, p: pl, call: q.Call, num: 1 + (q.CallN-1+c.rank)%9, calls: mizCalls,
		n: n, fuel: q.Fuel, gun: 100, mhz: pl.Mhz, radio: radio}
	c.f.name = fmt.Sprintf("%s %d", mizCalls[q.Call-1], c.f.num)
	if n == 1 {
		k.who = append(k.who, fmt.Sprintf("%s-1 (%s)", c.f.name, traffic.PlaneName(pl.ID)))
	} else {
		k.who = append(k.who, fmt.Sprintf("%s-1 … %d (%s)", c.f.name, n, traffic.PlaneName(pl.ID)))
	}
}

// depart places the flight and writes the first point of its route.
func (k *mizMaker) depart(c *crew) error {
	f, el := &c.f, k.f.ElevFt*geo.Ft
	var p tb
	switch c.start {
	case "froid", "chaud":
		if f.park = k.spots(k.g, f.p, f.n); f.park == nil {
			return fmt.Errorf(k.tr("%s n'a pas assez de places pour cet avion : demande moins de joueurs, un départ sur la piste ou un autre terrain."), k.f.Name)
		}
		t := [2]string{"TakeOffParking", "From Parking Area"}
		if c.start == "chaud" {
			t = [2]string{"TakeOffParkingHot", "From Parking Area Hot"}
		}
		for _, s := range f.park {
			f.at = append(f.at, [3]float64{s.X, s.Y, el})
		}
		p = mizPoint(t[0], t[1], f.at[0][0], f.at[0][1], el, 138.88888888889, nil)
		p["airdromeId"] = k.g.ID
	case "piste":
		f.at = [][3]float64{{k.g.X, k.g.Y, el}}
		p = mizPoint("TakeOff", "From Runway", k.g.X, k.g.Y, el, 138.88888888889, nil)
		p["airdromeId"] = k.g.ID
	case "bateau":
		f.at, f.ship, f.hdg = [][3]float64{{k.bx, k.by, 0}}, k.boat, k.bhdg
		p = mizPoint("TakeOffParking", "From Parking Area", k.bx, k.by, 0, 138.88888888889, nil)
		p["linkUnit"], p["helipadId"] = k.boat, k.boat
	case "vol":
		p = k.departInFlight(c)
	}
	f.pts = tl{p}
	return nil
}

// departInFlight places a flight in the air, heading for the airfield.
func (k *mizMaker) departInFlight(c *crew) tb {
	q, f, az := &k.q, &c.f, k.q.Az
	if az < 0 {
		az = k.open(k.f.Lat, k.f.Lon, q.Dist)
	}
	h, _ := k.top(k.f.Lat, k.f.Lon, az, q.Dist)
	alt := max(q.Alt*geo.Ft, h+300)
	c.lat, c.lon = offset(k.f.Lat, k.f.Lon, az+float64(c.rank)*6, q.Dist)
	x, y := k.put(c.lat, c.lon)
	f.hdg = hdgTo(x, y, k.g.X, k.g.Y)
	for i := range f.n {
		f.at = append(f.at, [3]float64{x - float64(i)*150, y + float64(i)*150, alt})
	}
	if c.rank == 0 {
		k.say("Départ en vol", fmt.Sprintf("%.0f NM / %03.0f°, %.0f ft", q.Dist, geo.Norm360(math.Round(az-k.f.MagVar)), math.Round(alt/geo.Ft/100)*100))
	}
	return mizPoint("Turning Point", "Turning Point", x, y, alt, c.cruise, nil)
}

// route goes over the points of the mission, then lands.
func (k *mizMaker) route(c *crew) {
	for _, w := range k.wps {
		k.leg(c, w)
	}
	if k.to != k.f && len(k.wps) == 0 {
		k.leg(c, mizWp{"MID", (c.lat + k.to.Lat) / 2, (c.lon + k.to.Lon) / 2, 0})
	}
	c.f.pts = append(c.f.pts, landing(k.gto, k.to.ElevFt*geo.Ft))
}

// leg adds a point to the route, above the terrain on the way.
func (k *mizMaker) leg(c *crew, w mizWp) {
	d := k.f.Local(w.lat, w.lon).Sub(k.f.Local(c.lat, c.lon))
	h, _ := k.top(c.lat, c.lon, d.Hdg(), d.Len()/geo.Nm)
	alt := w.alt
	if alt == 0 {
		alt = max(k.q.Alt*geo.Ft, h+300)
	}
	x, y := k.put(w.lat, w.lon)
	p := mizPoint("Turning Point", "Turning Point", x, y, alt, c.cruise, nil)
	p["name"] = w.name
	c.f.pts = append(c.f.pts, p)
	c.lat, c.lon = w.lat, w.lon
}
