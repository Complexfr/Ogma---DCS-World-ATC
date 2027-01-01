package atc

import (
	"math"
	"strings"

	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
)

// ---- State of the airfield --------------------------------------------------------

func (e *Engine) tellColour(r *request) {
	c := e.Colour()
	if c == "" {
		e.Say(r.p, "", "", "airfield colour not available")
		return
	}
	e.Say(r.p, "", "", "airfield colour %s, %s", c, model.Trim(e.WindText()+e.WxText()+e.QnhText()))
}

// askedRunway is the runway the pilot names, or the one they are about to use.
func (e *Engine) askedRunway(r *request) string {
	if r.q.Runway != "" {
		return r.q.Runway
	}
	if r.air && r.p.Rwy == "" {
		arr, _ := e.Runways()
		return arr
	}
	return e.Dep(r.p)
}

func (e *Engine) tellRunway(r *request) {
	rwy := e.askedRunway(r)
	e.Say(r.p, "", "", "runway %s, length %d meters, %d feet, airfield elevation %d feet", rwy, phrase.Round(e.F.Length, 50), phrase.Round(e.F.Length/geo.Ft, 100), int(math.Round(e.F.ElevFt)))
}

// tellRunwayState gives what pilots reported: DCS says nothing about the surface.
func (e *Engine) tellRunwayState(r *request) {
	s := "no braking action reported"
	for _, x := range strings.Split(strings.ToLower(e.Air.AtisText(e.State)), ". ") {
		if _, x, ok := strings.Cut(x, "pilot report, "); ok && strings.HasPrefix(x, "braking") {
			s = x
		}
	}
	rwy := e.askedRunway(r)
	if !e.Tr.SeesOthers {
		e.Say(r.p, "", "", "runway %s, %s, traffic information not available, maintain own lookout", rwy, s)
		return
	}
	if t := e.RunwayBusy(r.p); t != nil {
		e.Say(r.p, "", "", "runway %s, %s, %s on the runway", rwy, s, t.Kind().Spoken)
		return
	}
	e.Say(r.p, "", "", "runway %s is clear, %s", rwy, s)
}

func (e *Engine) tellTime(r *request) {
	e.Say(r.p, "", "", "time check %s", e.Clock(e.Now()).Format("1504"))
}

// tellCircuit counts the aircraft flying the circuit or on final.
func (e *Engine) tellCircuit(r *request) {
	if !e.Tr.SeesOthers {
		e.Say(r.p, "", "", "%s", e.TrafficReport(r.p))
		return
	}
	rwy, _ := e.Runways()
	n := 0
	for _, t := range e.Others(r.p) {
		if l, _ := t.Leg(e.F, rwy); l != "" && !t.Ground {
			n++
		}
	}
	if n == 0 {
		e.Say(r.p, "", "", "no other traffic in the circuit")
		return
	}
	e.Say(r.p, "", "", "%d aircraft in the circuit runway %s", n, rwy)
}

// specialVFR gives a special clearance only when the weather requires it.
func (e *Engine) specialVFR(r *request) {
	p := r.p
	if !e.Imc() {
		p.Pre += "special V F R not required, "
	} else {
		p.Svfr = false // the minima are said again, with the clearance or the refusal
	}
	p.IFR.On = false
	if p.Phase == model.PhHold {
		e.Say(p, "", "", "%s", e.ReadyCall(p))
		return
	}
	if r.ground {
		e.taxi(r)
		return
	}
	r.q.Intent = "inbound"
	e.Vectors.Inbound(p, r.q)
}

// ---- Kinds of departure ------------------------------------------------------------

// departureKind: a visual departure, or a radar departure for the others, since DCS has no
// published departure.
func (e *Engine) departureKind(r *request) {
	p := r.p
	if r.air {
		e.Say(p, "", "", "you appear to be airborne, say your intentions")
		return
	}
	if !strings.Contains(r.q.Norm, "visual departure") {
		if !strings.Contains(r.q.Norm, "radar departure") {
			p.Pre += "no published departure, expect radar departure, "
		}
		e.Instruments.WantIFR(p, r.q)
		return
	}
	p.Pre += "visual departure approved, maintain visual reference, "
	if p.Phase == model.PhHold {
		e.Say(p, "", "", "%s", e.ReadyCall(p))
		return
	}
	e.Ground.Taxi(p, r.q)
}

func (e *Engine) copyClearance(r *request) {
	if r.air {
		e.Say(r.p, "", "", "no clearance pending, say your intentions")
		return
	}
	e.Instruments.WantIFR(r.p, r.q)
}

// technicalStart lets the engines run before the clearance.
func (e *Engine) technicalStart(r *request) {
	if r.air {
		e.Say(r.p, "", "", "you appear to be airborne, say your intentions")
		return
	}
	r.p.Phase = model.PhStart
	e.PickDep(r.p, r.q)
	e.Say(r.p, "startup", r.p.Rwy, "technical start-up approved, runway in use %s, %sreport ready to copy clearance", r.p.Rwy, e.QnhText())
}

// formationDeparture: together, or one behind the other.
func (e *Engine) formationDeparture(r *request) {
	if !r.air {
		kind := "formation"
		if nlu.RegexpHas(`\b(trail|stream)\b`, r.q.Norm) {
			kind = "trail"
		}
		r.p.Pre += kind + " departure approved, "
	}
	r.q.Runway = ""
	e.takeoff(r)
}

// scramble: an alert aircraft calls the tower directly and leaves without delay.
func (e *Engine) scramble(r *request) {
	if r.air {
		e.unrestrictedClimb(r)
		return
	}
	r.p.Alerted = "alpha"
	if strings.Contains(r.q.Norm, "tango") {
		r.p.Alerted = "tango"
	}
	r.p.Pre += "roger " + r.p.Alerted + " scramble, "
	if !strings.Contains(r.q.Norm, "taxi") && (r.p.Phase != model.PhNew || strings.Contains(r.q.Norm, "ready")) {
		e.takeoff(r) // "scramble" in the message: a takeoff without delay
		return
	}
	e.Ground.Taxi(r.p, r.q)
}

func (e *Engine) runUp(r *request) {
	if r.air {
		e.Say(r.p, "", "", "you appear to be airborne, say your intentions")
		return
	}
	if r.o != nil && r.o.OnRunway(e.F) {
		e.Say(r.p, "", "", "negative run-up on the runway, vacate the runway when able")
		return
	}
	e.Say(r.p, "hold", "", "engine run-up approved, hold position, report complete")
}

func (e *Engine) intersection(r *request) {
	e.Say(r.p, "", "", "unable intersection departure, full length runway %s, %s", e.Dep(r.p), e.ReadyCall(r.p))
}
