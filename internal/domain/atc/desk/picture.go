package desk

import (
	"fmt"
	"math"
	"sort"

	"ogma/internal/config"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/traffic"
)

// Picture is what the radar shows: groups, friends and enemies.
type Picture struct {
	*State
}

// SideOf classifies an aircraft seen by the radar.
func (e *Picture) SideOf(t *traffic.Track) string {
	own := e.Tr.Own
	switch {
	case own == nil || t.Side == "" || own.Side == "":
		return "bogey"
	case t.Side == own.Side:
		return "friendly"
	case t.Side == "neutral":
		return "neutral"
	}
	return "hostile"
}

// Groups gathers the airborne traffic, from nearest to furthest from your aircraft.
func (e *Picture) Groups(within float64) []model.Group {
	o := e.Tr.Own
	if o == nil {
		return nil
	}
	var in []*traffic.Track
	for _, t := range e.Tr.List() {
		if t.Ground || t.GS < config.Tracks.Flying || t.Pos.Sub(o.Pos).Len() > within {
			continue
		}
		in = append(in, t)
	}
	sort.SliceStable(in, func(i, j int) bool { return in[i].Pos.Sub(o.Pos).Len() < in[j].Pos.Sub(o.Pos).Len() })
	var l []model.Group
next:
	for _, t := range in {
		s := e.SideOf(t)
		for i := range l {
			if g := &l[i]; g.Side == s && g.Lead.Pos.Sub(t.Pos).Len() < config.Awacs.GroupWidth && math.Abs(g.Lead.AltFt-t.AltFt) < 10000 {
				g.N++
				continue next
			}
		}
		l = append(l, model.Group{Lead: t, N: 1, Side: s, Dist: t.Pos.Sub(o.Pos).Len()})
	}
	return l
}

// Aspect says how the group presents itself to your aircraft.
func Aspect(t *traffic.Track, own geo.Vec) string {
	a := math.Abs(geo.AngDiff(t.Trk, own.Sub(t.Pos).Hdg()))
	c := phrase.Cardinal(t.Trk)
	switch {
	case a <= 20:
		return "hot"
	case a < 70:
		return "flank " + c
	case a <= 110:
		return "beam " + c
	}
	return "drag " + c
}

func (e *Picture) Braa(g model.Group) string {
	o, t := e.Tr.Own, g.Lead
	v := t.Pos.Sub(o.Pos)
	s := fmt.Sprintf("BRAA %s, %s, %s, %s, %s", e.Mag(v.Hdg()), phrase.Miles(v.Len()), model.Thousands(t.AltFt), Aspect(t, o.Pos), g.Side)
	if g.N > 1 {
		s += fmt.Sprintf(", %d contacts", g.N)
	}
	if n := model.ExactType(t.Type); g.Side != "bogey" && n != "" && n != "aircraft" {
		s += ", " + n
	}
	return s
}

// ground returns the ground vehicles of one side, enemy or friendly.
func (e *Picture) GroundTargets(foe bool) []*traffic.Track {
	var l []*traffic.Track
	for _, t := range e.Tr.Ships {
		if t.Land && e.SideOf(t) == map[bool]string{true: "hostile", false: "friendly"}[foe] {
			l = append(l, t)
		}
	}
	sort.Slice(l, func(i, j int) bool { return l[i].ID < l[j].ID })
	return l
}

// Target picks the nearest enemy group, within 40 miles.
func (e *Picture) Target() *model.Cluster {
	o := e.Tr.Own
	l := e.GroundTargets(true)
	if o == nil || len(l) == 0 {
		return nil
	}
	near := l[0]
	for _, t := range l {
		if t.Pos.Sub(o.Pos).Len() < near.Pos.Sub(o.Pos).Len() {
			near = t
		}
	}
	if near.Pos.Sub(o.Pos).Len() > config.Awacs.TargetWithin {
		return nil
	}
	c := &model.Cluster{}
	for _, t := range l {
		if t.Pos.Sub(near.Pos).Len() < 800 {
			c.List = append(c.List, t)
			c.Pos, c.Alt = c.Pos.Add(t.Pos), c.Alt+t.AltFt
		}
	}
	k := 1 / float64(len(c.List))
	c.Pos, c.Alt = c.Pos.Mul(k), c.Alt*k
	return c
}

// Friends: friendly vehicles closest to the target.
func (e *Picture) Friends(at geo.Vec) (string, float64) {
	bd := math.Inf(1)
	var b *traffic.Track
	for _, t := range e.GroundTargets(false) {
		if d := t.Pos.Sub(at).Len(); d < bd {
			b, bd = t, d
		}
	}
	if b == nil || bd > config.Awacs.NearTroops {
		return "no friendlies near", math.Inf(1)
	}
	return fmt.Sprintf("friendlies %s %d meters", phrase.Cardinal(b.Pos.Sub(at).Hdg()), phrase.Round(bd, 100)), bd
}

func (e *Picture) Alive() int {
	n := 0
	for _, id := range e.Cas.Ids {
		if t := e.Tr.Ships[id]; t != nil && e.Now().Sub(t.Seen) < config.Awacs.TargetSeen {
			n++
		}
	}
	return n
}

// ---- Alert, return to base and transponder check ---------------------------------

func (e *Picture) Foes(within float64) (l []model.Group) {
	for _, g := range e.Groups(within) {
		if g.Side == "hostile" {
			l = append(l, g)
		}
	}
	return
}

func (e *Picture) All() []*State { return append([]*State{e.State}, e.Peers...) }
