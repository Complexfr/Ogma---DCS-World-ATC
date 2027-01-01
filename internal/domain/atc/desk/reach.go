package desk

import (
	"math"
	"math/rand/v2"

	"ogma/internal/config"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
)

// Radio range: radio horizon (4/3 earth) and terrain between the antenna and the
// aircraft. Terrain is the highest point of 5 km cells: only a clear obstruction
// cuts the signal.

// antenna returns the location and altitude (feet) of a station's antenna. Without
// a known location, ok is false.
func (e *Radio) antenna(svc string) (at geo.Vec, ground, alt float64, ok bool) {
	elev := e.F.ElevFt
	switch svc {
	case station.Awacs, station.Civil, station.Military, station.Info:
		return
	case station.Marshal, station.Boat, station.BoatApp:
		if c := e.Ship(); c != nil {
			return c.Pos, 0, 130, true
		}
		return
	case station.Jtac:
		if e.Cas != nil {
			g := e.groundFt(e.Cas.Pos)
			return e.Cas.Pos, g, g + 10, true
		}
		if c := e.Picture.Target(); c != nil {
			return c.Pos, c.Alt, c.Alt + 10, true
		}
		return
	case station.Approach:
		return e.F.Center(), elev, elev + 200, true
	case station.Guard:
		return
	}
	return e.F.Center(), elev, elev + 100, true
}

func (e *Radio) groundFt(p geo.Vec) float64 {
	if r := geo.Reliefs[e.F.Map]; r != nil {
		lat, lon := e.F.Geo(p)
		if h, ok := r.At(lat, lon); ok {
			return h
		}
	}
	return 0
}

// Signal tells how well a station receives you: 1 very well, 0 not at all.
func (e *Radio) Signal(svc string) float64 {
	o := e.Tr.Own
	if o == nil || svc == station.Guard {
		return 1
	}
	at, ground, alt, ok := e.antenna(svc)
	if !ok {
		if svc == station.Awacs || station.EnRoute(svc) {
			// Many relays, or a very high antenna: only flying below the nearby ridges affects
			// the link.
			if top, _, in := e.F.Around(o.Pos, config.Radio.ReliefAround); in && !o.Ground && o.AltFt < top-1500 {
				return 0.4
			}
		}
		return 1
	}
	d := o.Pos.Sub(at).Len()
	if d < config.Radio.AlwaysHeard {
		return 1
	}
	q := 1.0
	reach := 1.23 * (math.Sqrt(math.Max(alt-ground, 0)) + math.Sqrt(math.Max(o.AltFt-ground, 30))) * geo.Nm
	switch x := d / reach; {
	case x > 1.05:
		return 0
	case x > 0.8:
		q = 1 - (x-0.8)*2.4
	}
	const step = 3000.0
	dir := at.Sub(o.Pos).Mul(1 / d)
	worst := 0.0
	for s := 8000.0; s < d-8000; s += step {
		line := o.AltFt + (alt-o.AltFt)*s/d - s*(d-s)/(2*geo.EarthRad)/geo.Ft
		worst = math.Max(worst, e.groundFt(o.Pos.Add(dir.Mul(s)))-line)
	}
	switch {
	case worst > config.Radio.ReliefBlocked:
		return 0
	case worst > config.Radio.ReliefWeak:
		q = math.Min(q, 0.65-0.3*(worst-config.Radio.ReliefWeak)/(config.Radio.ReliefBlocked-config.Radio.ReliefWeak))
	}
	return q
}

// reached tells whether the link exists; always true without realistic range.
func (e *Radio) InReach(svc string) bool {
	if !e.Range || !e.OnAir {
		return true
	}
	if svc == "" {
		svc = station.Tower
	}
	return e.Signal(svc) > 0
}

const TooFar = "hors de portée radio : monte ou rapproche-toi"

// WeakNote warns once in a while that the link is poor.
func (e *Radio) WeakNote(p *model.Pilot, svc string) {
	if e.Range && e.Signal(svc) < config.Radio.WeakUnder && e.Once(p, "weak", config.Radio.WeakEvery) {
		p.Pre += "you are weak and broken, "
	}
}

func (e *Radio) Readability(p *model.Pilot) string {
	if e.Range && e.OnAir && e.Signal(p.Svc) < config.Radio.WeakUnder {
		return "read you three by five"
	}
	return "read you five by five"
}

// Weaken adds the static and dropouts of a weak link.
func Weaken(x []float32, rate int, q, vol float64) []float32 {
	if q >= config.Radio.WeakUnder || rate == 0 {
		return x
	}
	bad := geo.Clamp((config.Radio.WeakUnder-q)/config.Radio.WeakUnder, 0, 1)
	gain, cut := 1.0, 0
	for i := range x {
		if cut--; cut <= 0 {
			cut = rate/20 + rand.IntN(rate/8)
			if gain = 1 - 0.3*bad; rand.Float64() < 0.12*bad {
				gain = 0.15
			}
		}
		n := (rand.Float64()*2 - 1) * (0.02 + 0.09*bad) * vol
		x[i] = float32(geo.Clamp(float64(x[i])*gain+n, -1, 1))
	}
	return x
}
