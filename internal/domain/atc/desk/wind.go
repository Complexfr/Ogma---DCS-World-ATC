package desk

import (
	"fmt"
	"math"
	"strings"

	"ogma/internal/config"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/traffic"
)

// Runways returns the runways in use. Terrain relief aside, the runway only
// changes if the wind really moves to the other side: it does not flip back and
// forth in a crosswind.
func (e *State) Runways() (arr, dep string) {
	if e.Force != "" {
		return e.Force, e.Force
	}
	if e.useF != e.F {
		e.useF, e.useArr, e.useDep = e.F, e.F.ArrCalm, e.F.DepCalm
	}
	// Airfields where the relief dictates an arrival direction and a departure
	// direction: keep them up to 6 knots of tailwind. Elsewhere, into the wind.
	calm, limit := !e.WindOK || e.WindKt < 3, 1.5
	if e.F.ArrCalm != e.F.DepCalm {
		limit = 6
		e.useArr, e.useDep = e.F.ArrCalm, e.F.DepCalm
	}
	limit = e.F.CalmTail(limit)
	if !calm && e.Tail(e.useArr) > limit {
		e.useArr = e.F.Other(e.useArr)
	}
	if !calm && e.Tail(e.useDep) > limit {
		e.useDep = e.F.Other(e.useDep)
	}
	return e.useArr, e.useDep
}

func (e *State) WindText() string {
	if !e.WindOK {
		return ""
	}
	if e.WindKt < 3 {
		return "wind calm, "
	}
	d := phrase.Round(geo.Norm360(e.WindDir), 10) % 360
	if d == 0 {
		d = 360
	}
	return fmt.Sprintf("wind %03d degrees %d knots, ", d, int(math.Round(e.WindKt)))
}

func (e *State) Mag(h float64) string { return phrase.HdgText(h - e.F.MagVar) }

func (e *State) PickDep(p *model.Pilot, q nlu.Parsed) {
	arr, dep := e.Runways()
	if q.Circuits {
		p.Circuits = true
	}
	switch {
	case q.Runway != "" && (q.Request || p.Rwy == ""):
		p.Rwy = q.Runway
	case p.Circuits:
		p.Rwy = arr // traffic pattern: same runway for takeoff and landing
	default:
		p.Rwy = dep
	}
}

// Turning: on the runway, but not yet aligned for takeoff.
func (e *State) Turning(p *model.Pilot, o *traffic.Track) bool {
	return o.GS > 5 && math.Abs(geo.AngDiff(o.Trk, e.F.RwyHdg(p.Rwy))) > 25
}

func (e *State) SetArr(p *model.Pilot, q nlu.Parsed) {
	arr, _ := e.Runways()
	switch {
	case q.Runway != "" && q.Request:
		p.Rwy = q.Runway
	case p.Phase != model.PhInbound && p.Phase != model.PhPattern && p.Phase != model.PhCleared || p.Rwy == "":
		p.Rwy = arr
	}
}

// LandSide: on the land side, gives the safe point to reach before any vectoring.
func (e *State) LandSide(p *model.Pilot, o *traffic.Track) string {
	d, c := e.F.Rel(p.Rwy, o.Pos)
	if e.F.Flat || !(d < -config.Vectors.LandSidePast || d < config.Vectors.LandSideShort && math.Abs(c) > config.Vectors.LandSideAside) {
		return ""
	}
	pt := &geo.Point{Name: "", Pos: e.F.From(p.Rwy, config.Vectors.LongFinal, 0)}
	for i := range e.F.Points {
		x := &e.F.Points[i]
		if a, _ := e.F.Rel(p.Rwy, x.Pos); a > 0 && e.F.Allowed(*x, p.Rwy) && (pt.Name == "" || o.Pos.Sub(x.Pos).Len() < o.Pos.Sub(pt.Pos).Len()) {
			pt = x
		}
	}
	to := e.ToPoint(o, pt)
	if pt.Name == "" {
		to = fmt.Sprintf("a %.0f mile final", config.Vectors.LongFinal/geo.Nm) + strings.TrimPrefix(to, "point ")
	}
	return to
}

func (e *State) OnAxis(p *model.Pilot, o *traffic.Track, wide float64) bool {
	d, c := e.F.Rel(p.Rwy, o.Pos)
	return d > config.Approach.AxisFrom && d < config.Approach.AxisTo && math.Abs(c) < wide*geo.Nm && math.Abs(c) < 0.15*d+config.Approach.AxisBase && math.Abs(geo.AngDiff(o.Trk, e.F.RwyHdg(p.Rwy))) < 40
}

func (e *State) Dep(p *model.Pilot) string {
	if p.Rwy != "" {
		return p.Rwy
	}
	_, d := e.Runways()
	return d
}
