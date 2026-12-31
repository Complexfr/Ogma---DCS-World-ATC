// Package traffic follows the aircraft, ships and vehicles seen in the mission.
package traffic

import (
	"math"
	"slices"
	"sort"
	"strings"
	"time"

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

type sample struct {
	t   time.Time
	P   geo.Vec
	alt float64
}

// Obs is a raw position received from DCS, Tacview or the simulator.
type Obs struct {
	ID, Pilot, Type string
	Side            string
	Hdg             float64
	Lat, Lon, AltM  float64
	AGLm            float64 // negative if unknown
	Land            bool    // vehicle, filed with the ships
}

func (t *Track) update(a *geo.Airfield, o Obs, now time.Time) {
	p := a.Local(o.Lat, o.Lon)
	if n := len(t.Hist); n > 0 && now.Sub(t.Hist[n-1].t) < 200*time.Millisecond {
		return
	}
	if o.Pilot != "" {
		t.Pilot = o.Pilot
	}
	if o.Type != "" {
		t.Type = o.Type
	}
	if o.Side != "" {
		t.Side = o.Side
	}
	if raw := [3]float64{o.Lat, o.Lon, o.AltM}; raw != t.Raw {
		if dt := now.Sub(t.rawAt).Seconds(); !t.rawAt.IsZero() && dt > 0 {
			t.step = p.Sub(t.Pos).Len() / dt / geo.Kt
		}
		t.Raw, t.rawAt = raw, now
	}
	t.Hdg, t.Land = o.Hdg, o.Land
	t.Pos, t.AltFt, t.Seen = p, o.AltM/geo.Ft, now
	t.Hist = append(t.Hist, sample{now, p, t.AltFt})
	for len(t.Hist) > 2 && now.Sub(t.Hist[0].t) > 2500*time.Millisecond {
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
	if t.Ground = agl < 18; !t.Ground {
		t.airAt = now
	} else {
		t.GndAt = now
	}
}

// touching: above the runway without having landed, or landed just short of the threshold.
func (t *Track) Touching(a *geo.Airfield, rwy string) bool {
	d, c := a.Rel(rwy, t.Pos)
	if math.Abs(c) > 200 || math.Abs(geo.AngDiff(t.Trk, a.RwyHdg(rwy))) > 30 {
		return false
	}
	if t.Ground {
		return t.GS > 50 && d > 0 && d < 400
	}
	return d <= 0 && -d < a.Length && t.Agl(a) < 400 && t.VS < 300
}

// Moving describes an aircraft rolling fast on the runway.
func (t *Track) Moving() string {
	if t.Ground && t.Seen.Sub(t.airAt) < time.Minute {
		return SpokenType(t.Type) + " landing"
	}
	return SpokenType(t.Type) + " departing"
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
	if t.Ground || t.Agl(a) > 4500 {
		return "", 0
	}
	d, c := a.Rel(rwy, t.Pos)
	off := math.Abs(geo.AngDiff(t.Trk, a.RwyHdg(rwy)))
	ac := math.Abs(c)
	switch {
	case d > -200 && d < 12*geo.Nm && ac < 500+0.18*math.Max(d, 0) && off < 40:
		return "final", math.Max(d, 0)
	case d > 0 && d < 5*geo.Nm && ac < 3.5*geo.Nm && off >= 40 && off < 140 && geo.AngDiff(t.Trk, a.RwyHdg(rwy))*c < 0:
		return "base", ac + d
	case d > -a.Length-2*geo.Nm && d < 4*geo.Nm && ac > 700 && ac < 4*geo.Nm && off >= 140:
		turn := math.Max(1.5*geo.Nm, d)
		return "downwind", (turn - d) + ac + turn
	}
	return "", 0
}

func (t *Track) Eta(dist float64) float64 { return dist / (math.Max(t.GS, 60) * geo.Kt) }

// Traffic holds the air situation.
type Traffic struct {
	F          *geo.Airfield
	Own        *Track
	Others     map[string]*Track
	Ships      map[string]*Track
	SeesOthers bool
	OwnPilot   string
	Crew       []string // other players in the same aircraft
}

func New(f *geo.Airfield) *Traffic {
	return &Traffic{F: f, Others: map[string]*Track{}, Ships: map[string]*Track{}}
}

func (tr *Traffic) SetOwn(o Obs, now time.Time) {
	if tr.Own == nil || now.Sub(tr.Own.Seen) > 10*time.Second || tr.F.Local(o.Lat, o.Lon).Sub(tr.Own.Pos).Len() > 3000 {
		tr.Own = &Track{ID: o.ID}
	}
	tr.Own.update(tr.F, o, now)
}

func (tr *Traffic) Put(o Obs, now time.Time) {
	t := tr.Others[o.ID]
	if t == nil || tr.F.Local(o.Lat, o.Lon).Sub(t.Pos).Len() > 5000 {
		t = &Track{ID: o.ID}
		tr.Others[o.ID] = t
	}
	t.update(tr.F, o, now)
}

// PutShip tracks a ship.
func (tr *Traffic) PutShip(o Obs, now time.Time) {
	t := tr.Ships[o.ID]
	if t == nil {
		t = &Track{ID: o.ID}
		tr.Ships[o.ID] = t
	}
	t.update(tr.F, o, now)
}

// frozen: went straight from flying speed to a dead stop, and not a centimetre
// since. DCS can leave the aircraft of a departed player like this; a real
// aircraft slows down first.
func (t *Track) frozen() bool {
	return t.step > 60 && t.Seen.Sub(t.rawAt) > 15*time.Second
}

func (tr *Traffic) Prune(now time.Time) {
	if tr.Own != nil && now.Sub(tr.Own.Seen) > 8*time.Second {
		tr.Own = nil
	}
	for id, t := range tr.Ships {
		if now.Sub(t.Seen) > 30*time.Second {
			delete(tr.Ships, id)
		}
	}
	for id, t := range tr.Others {
		if now.Sub(t.Seen) > 12*time.Second {
			delete(tr.Others, id)
		}
	}
}

// mine tells whether a name is that of the player or their crew: DCS and Tacview
// name the aircraft after only one of its occupants.
func (tr *Traffic) mine(name string) bool {
	return name != "" && (strings.EqualFold(name, tr.OwnPilot) || slices.ContainsFunc(tr.Crew, func(n string) bool { return PilotKey(n) == PilotKey(name) }))
}

// List returns the other aircraft, from nearest to farthest from the airfield,
// without the duplicate of the player that two sources can produce.
func (tr *Traffic) List() []*Track {
	var l []*Track
	for _, t := range tr.Others {
		if t.frozen() {
			continue
		}
		if o := tr.Own; o != nil {
			if tr.mine(t.Pilot) {
				continue
			}
			lag := math.Abs(o.Seen.Sub(t.Seen).Seconds()) + 0.7
			if t.Pilot != "" && o.Pilot != "" && !strings.EqualFold(t.Pilot, o.Pilot) {
				l = append(l, t) // another player, even in close formation
				continue
			}
			if t.Type == o.Type && o.Type != "" && t.Pos.Sub(o.Pos).Len() < 12+o.GS*geo.Kt*lag*0.6 && math.Abs(t.AltFt-o.AltFt) < 60 && math.Abs(t.GS-o.GS) < 15 {
				continue
			}
		} else if tr.mine(t.Pilot) {
			continue
		}
		l = append(l, t)
	}
	c := tr.F.Center()
	sort.Slice(l, func(i, j int) bool {
		di, dj := l[i].Pos.Sub(c).Len(), l[j].Pos.Sub(c).Len()
		if di != dj {
			return di < dj
		}
		return l[i].ID < l[j].ID
	})
	return l
}

var typeNames = []struct{ key, name string }{
	{"FA-18", "Hornet"}, {"F/A-18", "Hornet"}, {"F-16", "F-16"}, {"F-15", "F-15"}, {"F-14", "Tomcat"}, {"A-10", "A-10"}, {"AV8", "Harrier"}, {"AV-8", "Harrier"},
	{"M-2000", "Mirage"}, {"MIRAGE", "Mirage"}, {"JF-17", "JF-17"}, {"AJS37", "Viggen"}, {"F-86", "Sabre"}, {"F-5", "F-5"}, {"F-4", "Phantom"}, {"MIG", "MiG"},
	{"SU-", "Sukhoi"}, {"C-130", "Hercules"}, {"C130", "Hercules"}, {"KC", "tanker"}, {"IL-", "heavy transport"}, {"C-17", "heavy transport"}, {"L-39", "L-39"}, {"C-101", "C-101"},
	{"UH-1", "helicopter"}, {"MI-", "helicopter"}, {"AH-64", "helicopter"}, {"KA-", "helicopter"}, {"SA342", "helicopter"}, {"OH", "helicopter"}, {"CH-47", "helicopter"},
	{"YAK", "Yak"}, {"TF-51", "Mustang"}, {"P-51", "Mustang"}, {"SPIT", "Spitfire"},
}

func SpokenType(t string) string {
	u := strings.ToUpper(t)
	for _, x := range typeNames {
		if strings.HasPrefix(u, x.key) {
			return x.name
		}
	}
	return "aircraft"
}

func PilotKey(name string) string { return strings.ToLower(strings.TrimSpace(name)) }

// PlaneName writes the aircraft type the way it is read.
func PlaneName(t string) string {
	n, ok := map[string]string{"FA-18C_hornet": "F/A-18C Hornet", "M-2000C": "Mirage 2000C", "F-16C_50": "F-16C Viper", "F-15ESE": "F-15E Strike Eagle", "AV8BNA": "AV-8B Harrier", "A-10C_2": "A-10C II",
		"F-14B": "F-14B Tomcat", "F-4E-45MC": "F-4E Phantom II", "AH-64D_BLK_II": "AH-64D Apache", "CH-47Fbl1": "CH-47F Chinook", "Mi-24P": "Mi-24P Hind", "MiG-21Bis": "MiG-21bis", "AJS37": "AJS 37 Viggen", "OH58D": "OH-58D Kiowa"}[t]
	if !ok {
		return strings.ReplaceAll(t, "_", " ")
	}
	return n
}

var heavyTypes = []string{"C-17", "IL-76", "IL-78", "A-50", "E-3", "KC-", "KC1", "B-52", "B-1B", "TU-", "AN-30", "YAK-40", "C-5", "C-135"}

// heavy: aircraft whose wake turbulence bothers a fighter.
func (t *Track) Heavy() bool {
	u := strings.ToUpper(t.Type)
	for _, h := range heavyTypes {
		if strings.HasPrefix(u, h) && !strings.HasPrefix(u, "TU-22") {
			return true
		}
	}
	return false
}
