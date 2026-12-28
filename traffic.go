package main

import (
	"math"
	"slices"
	"sort"
	"strings"
	"time"
)

// Track est un aéronef suivi par l'ATC.
type Track struct {
	ID, Pilot, Type string
	Side            string  // camp, vide si inconnu
	Hdg             float64 // cap vrai, navires seulement
	Pos             Vec
	AltFt           float64
	GS              float64 // noeuds
	Trk             float64 // route vraie
	VS              float64 // ft/min
	Ground          bool
	Land            bool // véhicule
	Seen            time.Time
	hist            []sample
	airAt           time.Time // dernière fois en vol
	gndAt           time.Time // dernière fois au sol
	axis            float64   // axe de piste constaté, terrain à position approchée
	axisOf          *Airfield
	stuckAt         time.Time // arrêté sur une piste depuis
	raw             [3]float64
	rawAt           time.Time // dernier changement de la position reçue
	step            float64   // vitesse à ce moment, en nœuds
}

type sample struct {
	t   time.Time
	p   Vec
	alt float64
}

// Obs est une position brute reçue de DCS, de Tacview ou du simulateur.
type Obs struct {
	ID, Pilot, Type string
	Side            string
	Hdg             float64
	Lat, Lon, AltM  float64
	AGLm            float64 // négatif si inconnu
	Land            bool    // véhicule, rangé avec les navires
}

func (t *Track) update(a *Airfield, o Obs, now time.Time) {
	p := a.Local(o.Lat, o.Lon)
	if n := len(t.hist); n > 0 && now.Sub(t.hist[n-1].t) < 200*time.Millisecond {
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
	if raw := [3]float64{o.Lat, o.Lon, o.AltM}; raw != t.raw {
		if dt := now.Sub(t.rawAt).Seconds(); !t.rawAt.IsZero() && dt > 0 {
			t.step = p.Sub(t.Pos).Len() / dt / kt
		}
		t.raw, t.rawAt = raw, now
	}
	t.Hdg, t.Land = o.Hdg, o.Land
	t.Pos, t.AltFt, t.Seen = p, o.AltM/ft, now
	t.hist = append(t.hist, sample{now, p, t.AltFt})
	for len(t.hist) > 2 && now.Sub(t.hist[0].t) > 2500*time.Millisecond {
		t.hist = t.hist[1:]
	}
	if h := t.hist[0]; now.Sub(h.t) > 0 {
		dt := now.Sub(h.t).Seconds()
		v := p.Sub(h.p)
		t.GS = v.Len() / dt / kt
		if t.GS > 5 {
			t.Trk = v.Hdg()
		}
		t.VS = (t.AltFt - h.alt) / dt * 60
	}
	agl := o.AGLm / ft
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
	// L'origine d'un avion au sol se trouve à quelques mètres de hauteur.
	if t.Ground = agl < 18; !t.Ground {
		t.airAt = now
	} else {
		t.gndAt = now
	}
}

// touching : au-dessus de la piste sans être posé, ou posé juste avant le seuil.
func (t *Track) touching(a *Airfield, rwy string) bool {
	d, c := a.Rel(rwy, t.Pos)
	if math.Abs(c) > 200 || math.Abs(angDiff(t.Trk, a.RwyHdg(rwy))) > 30 {
		return false
	}
	if t.Ground {
		return t.GS > 50 && d > 0 && d < 400
	}
	return d <= 0 && -d < a.Length && t.agl(a) < 400 && t.VS < 300
}

// moving décrit un avion qui roule vite sur la piste.
func (t *Track) moving() string {
	if t.Ground && t.Seen.Sub(t.airAt) < time.Minute {
		return spokenType(t.Type) + " landing"
	}
	return spokenType(t.Type) + " departing"
}

func (t *Track) onRunway(a *Airfield) bool {
	d, c := a.Rel(a.RwyA, t.Pos)
	if a.rough {
		// Position approchée : l'axe est celui où l'avion roule vite.
		off := math.Abs(angDiff(t.Trk, a.Course))
		if t.Ground && t.GS > 40 && math.Abs(c) < 500 && min(off, 180-off) < 15 {
			t.axis, t.axisOf = c, a
		}
		if t.axisOf == a {
			return t.Ground && -d > -400 && -d < a.Length+400 && math.Abs(c-t.axis) < 40
		}
	}
	return t.Ground && -d > -30 && -d < a.Length+30 && math.Abs(c) < a.halfWidth()
}

func (t *Track) agl(a *Airfield) float64 { return t.AltFt - a.ElevFt }

// Leg situe un aéronef en vol dans le circuit d'une piste.
// dist est la distance restant à parcourir jusqu'au seuil, en mètres.
func (t *Track) Leg(a *Airfield, rwy string) (leg string, dist float64) {
	if t.Ground || t.agl(a) > 4500 {
		return "", 0
	}
	d, c := a.Rel(rwy, t.Pos)
	off := math.Abs(angDiff(t.Trk, a.RwyHdg(rwy)))
	ac := math.Abs(c)
	switch {
	case d > -200 && d < 12*nm && ac < 500+0.18*math.Max(d, 0) && off < 40:
		return "final", math.Max(d, 0)
	case d > 0 && d < 5*nm && ac < 3.5*nm && off >= 40 && off < 140 && angDiff(t.Trk, a.RwyHdg(rwy))*c < 0:
		return "base", ac + d
	case d > -a.Length-2*nm && d < 4*nm && ac > 700 && ac < 4*nm && off >= 140:
		turn := math.Max(1.5*nm, d)
		return "downwind", (turn - d) + ac + turn
	}
	return "", 0
}

func (t *Track) eta(dist float64) float64 { return dist / (math.Max(t.GS, 60) * kt) }

// Traffic contient la situation aérienne.
type Traffic struct {
	F          *Airfield
	Own        *Track
	Others     map[string]*Track
	Ships      map[string]*Track
	SeesOthers bool
	OwnPilot   string
	Crew       []string // autres joueurs du même avion
}

func newTraffic(f *Airfield) *Traffic {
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

// PutShip suit un navire.
func (tr *Traffic) PutShip(o Obs, now time.Time) {
	t := tr.Ships[o.ID]
	if t == nil {
		t = &Track{ID: o.ID}
		tr.Ships[o.ID] = t
	}
	t.update(tr.F, o, now)
}

// frozen : passé d'un coup de sa vitesse de vol à l'arrêt complet, et plus un
// centimètre depuis. DCS peut garder ainsi l'avion d'un joueur parti ; un vrai
// avion ralentit d'abord.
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

// mine dit si un nom est celui du joueur ou de son équipage : DCS et Tacview
// nomment l'avion d'après un seul de ses occupants.
func (tr *Traffic) mine(name string) bool {
	return name != "" && (strings.EqualFold(name, tr.OwnPilot) || slices.ContainsFunc(tr.Crew, func(n string) bool { return pilotKey(n) == pilotKey(name) }))
}

// List renvoie les autres aéronefs, du plus proche au plus éloigné du terrain,
// sans le double du joueur que deux sources peuvent produire.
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
				l = append(l, t) // autre joueur, même en patrouille serrée
				continue
			}
			if t.Type == o.Type && o.Type != "" && t.Pos.Sub(o.Pos).Len() < 12+o.GS*kt*lag*0.6 && math.Abs(t.AltFt-o.AltFt) < 60 && math.Abs(t.GS-o.GS) < 15 {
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

func spokenType(t string) string {
	u := strings.ToUpper(t)
	for _, x := range typeNames {
		if strings.HasPrefix(u, x.key) {
			return x.name
		}
	}
	return "aircraft"
}
