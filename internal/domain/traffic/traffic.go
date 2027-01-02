// Package traffic follows the aircraft, ships and vehicles seen in the mission.
package traffic

import (
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"ogma/internal/config"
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
	Heli            bool    // helicopter, according to DCS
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
	if tr.Own == nil || now.Sub(tr.Own.Seen) > config.Tracks.OwnLost || tr.F.Local(o.Lat, o.Lon).Sub(tr.Own.Pos).Len() > 3000 {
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

// Rebase puts the positions in the frame of another airfield: what has not moved stays where it is.
func (tr *Traffic) Rebase(f *geo.Airfield) {
	conv := func(t *Track) {
		t.Pos = f.Local(tr.F.Geo(t.Pos))
		for i, h := range t.Hist {
			t.Hist[i].P = f.Local(tr.F.Geo(h.P))
		}
	}
	if tr.Own != nil {
		conv(tr.Own)
	}
	for _, l := range []map[string]*Track{tr.Others, tr.Ships} {
		for _, t := range l {
			conv(t)
		}
	}
	tr.F = f
}

func (tr *Traffic) Prune(now time.Time) {
	if tr.Own != nil && now.Sub(tr.Own.Seen) > config.Tracks.OwnForget {
		tr.Own = nil
	}
	for id, t := range tr.Ships {
		if now.Sub(t.Seen) > config.Tracks.ShipForget {
			delete(tr.Ships, id)
		}
	}
	for id, t := range tr.Others {
		if now.Sub(t.Seen) > config.Tracks.Forget {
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

func PilotKey(name string) string { return strings.ToLower(strings.TrimSpace(name)) }
