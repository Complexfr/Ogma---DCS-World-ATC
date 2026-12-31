package atc

import (
	"fmt"
	"math"
	"regexp"
	"strings"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/traffic"
)

// FlightPlan is what control keeps from the filed flight plan.
type FlightPlan struct {
	Dest  *geo.Airfield
	Level int
	File  *Filed // full plan, nil for an old setting
	Save  func()
}

// navaid speaks the airfield's radio navigation aids, or another airfield's if
// named. They come from the DCS beacons.
func (e *Engine) navaid(p *Pilot, q nlu.Parsed, o *traffic.Track) {
	f := e.F
	if d := destOf(q.Norm, e.F); d != nil {
		f = d
	}
	spell := func(s string) string { return strings.Join(strings.Split(strings.ToUpper(s), ""), " ") }
	var l []string
	add := func(kind, key string) {
		if v := f.Nav[key]; v != "" {
			s := kind + " " + v
			if key == "t" {
				s = kind + " channel " + strings.TrimSuffix(v, "X") + " X-ray"
			}
			if id := f.Nav[key+"i"]; id != "" {
				s += ", identifier " + spell(id)
			}
			l = append(l, s)
		}
	}
	add("TACAN", "t")
	add("V O R", "v")
	add("N D B", "n")
	rwys := f.RunwayNames()
	if o == nil || p.Rwy != "" && f == e.F && f.ILS(p.Rwy) != "" {
		rwys = append([]string{}, p.Rwy)
	}
	for _, r := range rwys {
		if x := f.ILS(r); x != "" && len(l) < 5 {
			l = append(l, "I L S runway "+r+" "+x)
		}
	}
	if len(l) == 0 {
		e.say(p, "", "", "no navigation aid at %s", f.Name)
		return
	}
	e.say(p, "", "", "%s %s", f.Name, strings.Join(l, ", "))
}

// departQueue gives the departure sequence number when other aircraft are already
// taxiing or waiting near the runway, with a two-minute wait per aircraft.
func (e *Engine) departQueue(p *Pilot) string {
	hold := e.HoldPos(p, p.Rwy)
	n := 0
	for _, t := range e.Others(p) {
		if !t.Ground || t.OnRunway(e.F) {
			continue
		}
		v := hold.Sub(t.Pos)
		if v.Len() < 150 || t.GS > 4 && t.GS < 45 && v.Len() < 4000 && math.Abs(geo.AngDiff(t.Trk, v.Hdg())) < 70 {
			n++
		}
	}
	if n < 2 {
		return ""
	}
	return fmt.Sprintf("number %d for departure, expect %d minutes delay, ", n+1, 2*n)
}

// ---- Control and the plan ---------------------------------------------------

// FiledPlan is the plan filed for this theatre.
func (e *Engine) FiledPlan() *Filed {
	if f := e.Plan.File; f != nil && f.Plan.Map == e.F.Map {
		return f
	}
	return nil
}

// planGreet acknowledges the plan on first contact on the ground.
func (e *Engine) planGreet(p *Pilot) {
	if f := e.FiledPlan(); f != nil && !f.Told && f.Closed == "" && p.ID == "own" {
		f.Told = true
		p.pre += "flight plan received, "
		if f.Plan.N > 1 && p.Flight < 2 {
			p.Flight = f.Plan.N
		}
	}
}

var (
	rePlanClose = regexp.MustCompile(`\b(clos\w*|cancel\w*|terminat\w*)\b`)
	rePlanOpen  = regexp.MustCompile(`\b(activat\w*|open\w*)\b`)
	rePlanFile  = regexp.MustCompile(`\b(file|filing)\b`)
)

// planAsk answers a question about the flight plan.
func (e *Engine) planAsk(p *Pilot, q nlu.Parsed) {
	f := e.FiledPlan()
	said, text := e.hhmm()
	switch {
	case f == nil && rePlanFile.MatchString(q.Norm):
		e.say(p, "", "", "unable to copy a flight plan on this frequency, file it before the flight")
	case f == nil:
		e.say(p, "", "", "no flight plan on file")
	case rePlanClose.MatchString(q.Norm):
		if f.Closed == "" {
			f.Closed = text
			e.Plan.dirty()
		}
		e.say(p, "", "", "flight plan closed at %s", said)
	case f.Closed != "":
		e.say(p, "", "", "your flight plan is closed")
	case rePlanOpen.MatchString(q.Norm):
		if f.Active == "" {
			f.Active = text
			e.Plan.dirty()
		}
		e.say(p, "", "", "flight plan activated at %s", said)
	default:
		f.Told = true
		to, lvl, off := "", "", ""
		if d := e.Plan.Dest; d != nil {
			to = " to " + d.Name
		}
		if f.Plan.Level > 0 {
			lvl = ", " + e.Lvl(f.Plan.Level)
		}
		if f.Plan.Off != "" {
			off = ", estimated off-block time " + strings.Replace(f.Plan.Off, ":", "", 1)
		}
		e.say(p, "", "", "flight plan on file%s%s%s", to, lvl, off)
	}
}

func (f FlightPlan) dirty() {
	if f.Save != nil {
		f.Save()
	}
}

// PlanTick activates the plan at takeoff and closes it after landing.
func (e *Engine) PlanTick(p *Pilot, o *traffic.Track, quiet bool) {
	f := e.FiledPlan()
	if f == nil || f.Closed != "" || p.ID != "own" {
		return
	}
	said, text := e.hhmm()
	if !o.Ground {
		if f.Active == "" && o.Agl(e.F) > 300 && o.GS > 60 {
			f.Active = text
			e.Plan.dirty()
		}
		return
	}
	d := e.Plan.Dest
	end := d != nil && e.F.Main() == d || f.Plan.Alt != "" && e.F.Main() == geo.FieldNamed(f.Plan.Map, f.Plan.Alt)
	if f.Active == "" || !end || o.GS > 30 || o.OnRunway(e.F) || !quiet || p.Phase != PhRollout && !p.Landed {
		return
	}
	f.Closed = text
	e.Plan.dirty()
	e.say(p, "", "", "flight plan closed at %s", said)
}
