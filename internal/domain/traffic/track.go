package traffic

import (
	"math"
	"time"

	"ogma/internal/config"
	"ogma/internal/domain/aircraft"
	"ogma/internal/domain/geo"
)

// Track is an aircraft tracked by ATC.
type Track struct {
	ID, Pilot, Type string
	Side            string  // side, empty if unknown
	Hdg             float64 // true heading, ships only
	Pos             geo.Vec
	AltFt           float64
	GS              float64 // knots
	Trk             float64 // true track
	VS              float64 // ft/min
	Ground          bool
	Land            bool // vehicle
	Heli            bool // helicopter, according to DCS
	Seen            time.Time
	Hist            []sample
	airAt           time.Time // last time in flight
	GndAt           time.Time // last time on the ground
	axis            float64   // observed runway axis, airfield with approximate position
	axisOf          *geo.Airfield
	StuckAt         time.Time // stopped on a runway since
	Raw             [3]float64
	rawAt           time.Time // last change of the received position
	step            float64   // speed at that moment, in knots
}

func (t *Track) update(a *geo.Airfield, o Obs, now time.Time) {
	p := a.Local(o.Lat, o.Lon)
	if n := len(t.Hist); n > 0 && now.Sub(t.Hist[n-1].t) < config.Tracks.Every {
		return
	}
	t.identify(o)
	if raw := [3]float64{o.Lat, o.Lon, o.AltM}; raw != t.Raw {
		if dt := now.Sub(t.rawAt).Seconds(); !t.rawAt.IsZero() && dt > 0 {
			t.step = p.Sub(t.Pos).Len() / dt / geo.Kt
		}
		t.Raw, t.rawAt = raw, now
	}
	t.Hdg, t.Land = o.Hdg, o.Land
	t.Pos, t.AltFt, t.Seen = p, o.AltM/geo.Ft, now
	t.Hist = append(t.Hist, sample{now, p, t.AltFt})
	for len(t.Hist) > 2 && now.Sub(t.Hist[0].t) > config.Tracks.History {
		t.Hist = t.Hist[1:]
	}
	if h := t.Hist[0]; now.Sub(h.t) > 0 {
		dt := now.Sub(h.t).Seconds()
		v := p.Sub(h.P)
		t.GS = v.Len() / dt / geo.Kt
		if t.GS > 5 {
			t.Trk = v.Hdg()
		}
		t.VS = (t.AltFt - h.alt) / dt * 60
	}
	agl := o.AGLm / geo.Ft
	if o.AGLm < 0 {
		if p.Sub(a.Center()).Len() < 3000 {
			agl = t.AltFt - a.ElevFt
		} else {
			agl = 1000
			if t.GS < 3 {
				agl = 0
			}
		}
	}
	// The origin of an aircraft on the ground is a few metres up.
	if t.Ground = agl < config.Tracks.GroundUnder; !t.Ground {
		t.airAt = now
	} else {
		t.GndAt = now
	}
}

// identify keeps what the source says of the aircraft: not every source says everything.
func (t *Track) identify(o Obs) {
	if o.Pilot != "" {
		t.Pilot = o.Pilot
	}
	if o.Type != "" && o.Type != t.Type {
		t.Type, t.Heli = o.Type, false
	}
	t.Heli = t.Heli || o.Heli
	if o.Side != "" {
		t.Side = o.Side
	}
}

// Touching: above the runway without having landed, or landed just short of the threshold.
func (t *Track) Touching(a *geo.Airfield, rwy string) bool {
	d, c := a.Rel(rwy, t.Pos)
	if math.Abs(c) > config.Tracks.TouchAside || math.Abs(geo.AngDiff(t.Trk, a.RwyHdg(rwy))) > config.Tracks.TouchTrack {
		return false
	}
	if t.Ground {
		return t.GS > 50 && d > 0 && d < 400
	}
	return d <= 0 && -d < a.Length && t.Agl(a) < 400 && t.VS < 300
}

// Kind tells what Ogma knows about this aircraft.
func (t *Track) Kind() aircraft.Type { return aircraft.Seen(t.Type, t.Heli) }

// Alike says whether both aircraft can be in the same formation.
func (t *Track) Alike(o *Track) bool { return aircraft.Alike(t.Kind(), o.Kind()) }

// Moving describes an aircraft rolling fast on the runway.
func (t *Track) Moving() string {
	if t.Ground && t.Seen.Sub(t.airAt) < config.Tracks.JustLanded {
		return t.Kind().Spoken + " landing"
	}
	return t.Kind().Spoken + " departing"
}

func (t *Track) OnRunway(a *geo.Airfield) bool {
	d, c := a.Rel(a.RwyA, t.Pos)
	if a.Rough {
		// Approximate position: the axis is the one along which the aircraft rolls fast.
		off := math.Abs(geo.AngDiff(t.Trk, a.Course))
		if t.Ground && t.GS > 40 && math.Abs(c) < 500 && min(off, 180-off) < 15 {
			t.axis, t.axisOf = c, a
		}
		if t.axisOf == a {
			return t.Ground && -d > -400 && -d < a.Length+400 && math.Abs(c-t.axis) < 40
		}
	}
	return t.Ground && -d > -30 && -d < a.Length+30 && math.Abs(c) < a.HalfWidth()
}

func (t *Track) Agl(a *geo.Airfield) float64 { return t.AltFt - a.ElevFt }

// Leg places an aircraft in flight in a runway's traffic pattern. dist is the
// distance left to fly to the threshold, in metres.
func (t *Track) Leg(a *geo.Airfield, rwy string) (leg string, dist float64) {
	if t.Ground || t.Agl(a) > config.Tracks.PatternTop {
		return "", 0
	}
	d, c := a.Rel(rwy, t.Pos)
	off := math.Abs(geo.AngDiff(t.Trk, a.RwyHdg(rwy)))
	ac := math.Abs(c)
	switch {
	case d > -config.Tracks.FinalPast && d < config.Tracks.Final && ac < config.Tracks.FinalBase+config.Tracks.FinalSlope*math.Max(d, 0) && off < config.Tracks.FinalTrack:
		return "final", math.Max(d, 0)
	case d > 0 && d < config.Tracks.BaseAhead && ac < config.Tracks.BaseAside && off >= config.Tracks.FinalTrack && off < config.Tracks.DownwindTrack && geo.AngDiff(t.Trk, a.RwyHdg(rwy))*c < 0:
		return "base", ac + d
	case d > -a.Length-config.Tracks.DownwindPast && d < config.Tracks.DownwindAhead && ac > config.Tracks.DownwindMin && ac < config.Tracks.DownwindAside && off >= config.Tracks.DownwindTrack:
		turn := math.Max(config.Tracks.TurnMin, d)
		return "downwind", (turn - d) + ac + turn
	}
	return "", 0
}

func (t *Track) Eta(dist float64) float64 {
	return dist / (math.Max(t.GS, config.Tracks.EtaSpeed) * geo.Kt)
}

// frozen: went straight from flying speed to a dead stop, and not a centimetre
// since. DCS can leave the aircraft of a departed player like this; a real
// aircraft slows down first.
func (t *Track) frozen() bool {
	return t.step > 60 && t.Seen.Sub(t.rawAt) > config.Tracks.Frozen
}

// Heavy: aircraft whose wake turbulence bothers a fighter.
func (t *Track) Heavy() bool { return t.Kind().Heavy }
