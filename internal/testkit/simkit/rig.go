// Package simkit flies the simulator in accelerated time for the tests.
package simkit

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/sim"
)

// Rig flies the simulator in accelerated time.
type Rig struct {
	T    *testing.T
	E    *atc.Engine
	S    *sim.Sim
	P    *model.Pilot
	Now  time.Time
	Out  []string
	Last string

	late int // steps since the phase no longer fits the aircraft
}

func NewRig(t *testing.T, place string) *Rig {
	r := &Rig{T: t, E: atc.New(geo.Batumi), S: sim.New(geo.Batumi), Now: time.Unix(1e9, 0)}
	r.S.Place(place)
	r.E.Now = func() time.Time { return r.Now }
	r.E.Out = func(p *model.Pilot, s string) {
		HeardMsg(t, p, s)
		r.Last = s
		r.Out = append(r.Out, s)
		o := r.E.Tr.Own
		d, c := geo.Batumi.Rel("13", o.Pos)
		fmt.Printf("  [%4.0fs %-8s d=%5.1f c=%5.1f %4.0fft %3.0fkt] ATC   %s\n", r.Now.Sub(time.Unix(1e9, 0)).Seconds(), p.Phase, d/geo.Nm, c/geo.Nm, o.AltFt, o.GS, s)
	}
	r.P = r.E.Pilot("own", "Colt 1-1")
	r.Run(3)
	return r
}

func (r *Rig) Step() {
	r.Now = r.Now.Add(250 * time.Millisecond)
	r.S.Step(0.25, r.P)
	r.S.Feed(r.E, r.Now)
	if r.Now.UnixMilli()%1000 == 0 {
		r.E.Tick()
	}
	r.phase()
}

// phase checks, on every simulated flight, that the phase follows the aircraft: thirty seconds after it
// took off or stopped, ATC no longer takes it for what it was (docs/adr/0011).
func (r *Rig) phase() {
	o, p := r.E.Tr.Own, r.E.Pilots["own"]
	if o == nil || p == nil || r.T == nil { // without a test: random messages, which make no sense
		return
	}
	wrong := false
	switch p.Phase {
	case model.PhStart, model.PhTaxi, model.PhHold, model.PhLineup, model.PhRollout:
		wrong = !o.Ground
	case model.PhDep, model.PhInbound, model.PhPattern, model.PhEnroute:
		wrong = o.Ground && o.GS < 30
	case model.PhNew, model.PhTakeoff, model.PhCleared, model.PhLeft:
	default:
		r.T.Fatalf("unknown phase %q", p.Phase)
	}
	if r.late++; !wrong {
		r.late = 0
	}
	if r.late == 120 {
		r.T.Errorf("the phase is still %q, on the ground: %v, %.0f kt", p.Phase, o.Ground, o.GS)
	}
}

func (r *Rig) Run(sec float64) {
	for i := 0; i < int(sec*4); i++ {
		r.Step()
	}
}
func (r *Rig) Hear(s string) {
	fmt.Println("  PILOTE", s)
	r.Last = ""
	r.E.Hear(r.P, s)
	Echo(r.E, r.P, &r.Last)
}

// Cleared: "line up and wait", then the clearance once aligned.
func (r *Rig) Cleared() {
	r.T.Helper()
	r.Want("line up and wait")
	ok := r.Said("cleared for takeoff")
	r.Until(400, "takeoff clearance", ok)
	for _, s := range r.Out {
		if strings.Contains(s, "cleared for takeoff") {
			r.Last = s
		}
	}
}
func (r *Rig) Want(sub string) {
	r.T.Helper()
	if !strings.Contains(r.Last, sub) {
		r.T.Errorf("answer %q, want %q", r.Last, sub)
	}
}
func (r *Rig) Until(sec float64, what string, f func() bool) {
	r.T.Helper()
	for i := 0; i < int(sec*4); i++ {
		if f() {
			return
		}
		r.Step()
	}
	d, c := geo.Batumi.Rel("13", r.E.Tr.Own.Pos)
	r.T.Fatalf("timed out: %s (phase %s, d=%.1f c=%.1f)", what, r.P.Phase, d/geo.Nm, c/geo.Nm)
}
func (r *Rig) Said(sub string) func() bool {
	n := len(r.Out)
	return func() bool {
		for _, s := range r.Out[n:] {
			if strings.Contains(s, sub) {
				return true
			}
		}
		return false
	}
}
func (r *Rig) Leg(l string) func() bool {
	return func() bool { x, _ := r.E.Tr.Own.Leg(geo.Batumi, "13"); return x == l }
}
func (r *Rig) Stopped() bool { return r.E.Tr.Own.GS < 1 }
