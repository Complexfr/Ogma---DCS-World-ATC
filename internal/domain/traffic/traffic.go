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
