package atc

import (
	"fmt"
	"strings"
	"time"

	"ogma/internal/domain/nlu"
	"ogma/internal/domain/traffic"
)

// local handles a named departure or recovery. True if the message was handled.
func (e *Engine) local(p *Pilot, q nlu.Parsed, o *traffic.Track) bool {
	name, rec := q.Local, q.LocalRec
	ground := o != nil && o.Ground
	if q.Intent != "local" {
		if name != "" && !rec && ground {
			p.local = name
		}
		return false
	}
	if name == "" {
		rec = !ground && !strings.Contains(q.Norm, "departure")
	}
	arr, dep := e.Runways()
	rwy := dep
	if rec {
		rwy = arr
	}
	if q.Runway != "" {
		rwy = q.Runway
	} else if p.Rwy != "" && (rec == !ground) {
		rwy = p.Rwy
	}
	kind := "departure"
	if rec {
		kind = "recovery"
	}
	if name == "" {
		if l := e.F.LocalNames(rec, rwy); l != "" {
			e.say(p, "", "", "runway %s in use, %s available, %s", rwy, kind, l)
		} else {
			e.say(p, "", "", "no published %s for runway %s", kind, rwy)
		}
		return true
	}
	pr := e.F.LocalFor(name, rec, rwy)
	switch {
	case pr == nil:
		if l := e.F.LocalNames(rec, rwy); l != "" {
			e.say(p, "", "", "unable %s %s, runway %s in use, %s available, %s", name, kind, rwy, kind, l)
		} else {
			e.say(p, "", "", "unable %s %s, runway %s in use", name, kind, rwy)
		}
	case !rec:
		p.local = pr.Name
		text := fmt.Sprintf("%s departure approved runway %s, %s", pr.Name, rwy, pr.Text)
		if ground && (p.Phase == PhNew || p.Phase == PhStart) && strings.Contains(q.Norm, "taxi") && !strings.Contains(q.Norm, "after") {
			p.Rwy = rwy
			p.pre = text + ", "
			q.Intent = "taxi"
			e.taxi(p, q)
			return true
		}
		e.say(p, "local", rwy, "%s", text)
	default:
		if ground {
			e.say(p, "", "", "you appear to be on the ground, say your request")
			return true
		}
		p.stopIFR(true)
		p.Rwy, p.Phase, p.Pending, p.Vector = rwy, PhInbound, "", false
		p.Overhead = !strings.Contains(q.Norm, "straightin")
		rep := "report 10 miles"
		p.Via = ""
		if pt := e.F.Point(strings.ToLower(pr.Report)); pt != nil {
			p.Via, p.viaAt, rep = pt.Key, time.Time{}, "report point "+pt.Name
		}
		e.say(p, "join", rwy, "%s recovery approved runway %s, %s%s%s, %s%s", pr.Name, rwy, e.WindText(), e.QnhText(), pr.Text, rep, e.trafficTail(p))
	}
	return true
}

// localTail repeats the local departure in the takeoff clearance.
func (e *Engine) localTail(p *Pilot) string {
	pr := e.F.LocalFor(p.local, false, p.Rwy)
	if p.local == "" || pr == nil {
		return ""
	}
	return ", " + pr.Name + " departure, report airborne"
}
