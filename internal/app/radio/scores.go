package radio

import (
	"math"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/app/core"
	"ogma/internal/app/logs"
	"ogma/internal/app/multi"
	"ogma/internal/config"
	"ogma/internal/domain/aircraft"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/atc/tactical"
	"ogma/internal/domain/atc/tower"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/traffic"
)

// Scores scores the weapons at the range.
type Scores struct {
	*core.Base
	Session *logs.Session
	Sharing *multi.Sharing

	Book *model.Book     // range scores
	Fire tactical.Firing // munitions in the air
}

// Shots receives the munitions in the air, ten times a second (lock held).
func (a *Scores) Shots(m dcs.ExportMsg, now time.Time) {
	x, e := &a.Fire, a.E
	if x.Shots == nil || x.F == nil || x.F.Main() != e.F.Main() { // positions are in the airfield's frame
		x.Shots, x.Salvos, x.F = map[string]*tactical.Shot{}, map[string]*tactical.Salvo{}, e.F
	}
	here := map[string]bool{}
	for _, r := range m.L {
		if len(r) < 6 {
			continue
		}
		id, _ := r[0].(string)
		name, _ := r[1].(string)
		var v [4]float64
		for i := range v {
			v[i], _ = r[i+2].(float64)
		}
		pos := x.F.Local(v[0], v[1])
		here[id] = true
		s := x.Shots[id]
		if s == nil {
			s = &tactical.Shot{Name: tactical.GunName(name), Bomb: tower.ReBomb.MatchString(name), P1: pos, A1: v[2], T1: now}
			s.By, s.Hdg = a.shooter(x.F, pos, v[2], now)
			s.Unknown = s.By == ""
			x.Shots[id] = s
		}
		s.P0, s.A0, s.T0 = s.P1, s.A1, s.T1
		s.P1, s.A1, s.T1, s.Ground = pos, v[2], now, v[3]
	}
	for id, s := range x.Shots {
		if here[id] {
			continue
		}
		delete(x.Shots, id)
		if i := s.End(); s.Bomb && s.A1-s.Ground < 120 && a.E.Bombed(i.Pos, x.F) {
			a.LogLine("info", "Bombe sur une piste : elle est fermée.", "")
		}
		if s.Unknown {
			continue
		}
		k := x.Salvos[s.By]
		if k == nil {
			k = &tactical.Salvo{}
			x.Salvos[s.By] = k
		}
		k.L, k.At = append(k.L, s.End()), now
	}
}

// shooter picks the nearest aircraft at the time of release; pos is in the frame of f, which
// is no longer that of the aircraft after a change of runway.
func (a *Scores) shooter(f *geo.Airfield, pos geo.Vec, alt float64, now time.Time) (string, float64) {
	id, hdg, best := "", 0.0, 400.0
	try := func(t *traffic.Track, name string) {
		if t == nil || now.Sub(t.Seen) > config.Crew.ShooterFresh || t.Ground {
			return
		}
		p := f.Local(a.E.F.Geo(t.Pos)).Add(geo.DirVec(t.Trk).Mul(t.GS * geo.Kt * now.Sub(t.Seen).Seconds()))
		if d := math.Hypot(p.Sub(pos).Len(), t.AltFt*geo.Ft-alt); d < best {
			id, hdg, best = name, t.Trk, d
		}
	}
	try(a.E.Tr.Own, "own")
	for _, t := range a.E.Tr.List() {
		try(t, t.ID)
	}
	return id, hdg
}

// ScoreTick announces finished salvos, once a second (lock held).
func (a *Scores) ScoreTick(now time.Time) {
	x := &a.Fire
	for by, k := range x.Salvos {
		busy := false
		for _, s := range x.Shots {
			busy = busy || s.By == by && now.Sub(s.T1) < config.Crew.ScoreGap
		}
		if busy && now.Sub(k.At) < config.Crew.ScoreEvery || now.Sub(k.At) < config.Crew.ScoreMin {
			continue
		}
		delete(x.Salvos, by)
		e, who, plane := a.E, a.Player, a.Plane
		if by != "own" {
			if e = nil; a.Sharing.Sh != nil {
				for _, y := range a.Sharing.Sh.Seats {
					if !y.Host && y.Eng.Tr.Own != nil && y.Eng.Tr.Own.ID == by {
						e, who, plane = y.Eng, y.Peer.Name, y.Eng.Tr.Own.Type
					}
				}
			}
		}
		if e == nil {
			continue
		}
		if who == "" {
			who = a.Own().Callsign
		}
		if s, ok := e.Ranges.Spot(k.L, x.Targets, x.F); ok {
			s.Who, s.Plane, s.At = who, aircraft.Of(plane).Name, now
			a.Book.Add(s)
			if by == "own" {
				a.LogLine("info", s.French(), "")
				a.Session.Note("vol", s.French(), nil)
			}
			e.Ranges.CallSpot(&s)
		} else {
			e.Ranges.CallSpot(nil)
		}
	}
}
