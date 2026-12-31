package atc_test

import (
	"strings"
	"testing"
	"time"

	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/traffic"
	"ogma/internal/testkit/simkit"
)

func TestClosedArrival(t *testing.T) {
	r := simkit.NewRig(t, "inbound")
	r.Hear("Batumi Tower, Colt 1-1, inbound for landing")
	r.Run(8)
	said := r.Said("runway 13 closed for repairs, expect 45 minutes, alternate Kobuleti")
	r.E.ToggleRwy()
	r.Until(10, "annonce de fermeture", said)
	r.Hear("Colt 1-1, request landing")
	r.Want("closed for repairs")
	n := len(r.Out)
	r.Run(120)
	for _, s := range r.Out[n:] {
		if strings.Contains(s, "cleared to land") {
			t.Error("landing cleared on a closed runway:", s)
		}
	}
	if !strings.Contains(r.E.AtisText(), "Runway 13 31 closed") {
		t.Error(r.E.AtisText())
	}
	open := r.Said("runway 13 open")
	r.E.ToggleRwy()
	r.Until(20, "reopening", open)
}

func TestClosedDeparture(t *testing.T) {
	r := simkit.NewRig(t, "hold")
	r.E.ToggleRwy()
	r.Hear("Batumi Tower, Colt 1-1, ready for departure")
	r.Want("closed for repairs")
	r.Now = r.Now.Add(46 * time.Minute)
	r.E.Tr.Own.Seen = r.Now
	r.Until(20, "reopening", r.Said("runway 31 open, report ready"))
	r.Hear("Colt 1-1, ready for departure")
	r.Cleared()
}

func TestWreck(t *testing.T) {
	r := simkit.NewRig(t, "inbound")
	r.Hear("Batumi Tower, Colt 1-1, inbound for landing")
	said := r.Said("disabled aircraft on the runway")
	r.Until(140, "wreck spotted", func() bool {
		r.Put("w", "Su-25T", "", geo.Batumi.Center(), 33, 0, 0)
		return said()
	})
	r.Until(40, "reopening", r.Said("open"))
}

// Several runways: the other one takes over.
func TestClosedOther(t *testing.T) {
	f := geo.FieldNamed("Nevada", "Nellis")
	e := atc.New(f)
	now := time.Unix(1e9, 0)
	e.Now = func() time.Time { return now }
	var out string
	e.Out = func(p *model.Pilot, s string) { simkit.HeardMsg(t, p, s); out = s }
	p := e.Pilot("own", "Colt 1-1")
	lat, lon := f.Geo(f.Center().Add(geo.Vec{X: 0, Y: 20 * geo.Nm}))
	for i := range 4 {
		e.Tr.SetOwn(traffic.Obs{ID: "1", Type: "F-16C_50", Lat: lat - float64(i)*0.001, Lon: lon, AltM: 2500, AGLm: 1800}, now)
		now = now.Add(time.Second)
	}
	e.ToggleRwy()
	e.Hear(p, "Nellis Tower, Colt 1-1, inbound for landing")
	if !strings.Contains(out, "closed") || !strings.Contains(out, "expect runway") || e.F == f {
		t.Error(out, e.F.RwyA)
	}
}

func TestSlips(t *testing.T) {
	e := atc.New(geo.Batumi)
	now := time.Unix(1e9, 0)
	e.Now = func() time.Time { return now }
	p := e.Pilot("own", "Colt 1-1")
	for _, x := range []struct {
		kind     int
		in, want string
	}{
		{0, "Colt 1-1, runway 13, cleared for takeoff.", "Colt 1-1, runway 31, correction, runway 13, cleared for takeoff."},
		{0, "Colt 1-1, transpondez 2305.", "Colt 1-1, transpondez 2350, correction, transpondez 2305."},
		{1, "Colt 1-1, taxi to parking.", "Colt 1-2, correction, Colt 1-1, taxi to parking."},
		{0, "Colt 1-1, roger.", "Colt 1-1, roger."},
	} {
		if s := e.SlipAs(p, x.in, x.kind); s != x.want {
			t.Errorf("%q", s)
		}
	}
	if s := e.SlipAs(p, "Colt 1-1, taxi, QNH 998 hectopascals.", 2); s != "Colt 1-1, taxi, QNH 1008." || p.Fix != "correction, QNH 998 hectopascals" {
		t.Error(s, p.Fix)
	}
	said := ""
	e.Out = func(p *model.Pilot, s string) { simkit.HeardMsg(t, p, s); said = s }
	if !e.Caught(p, "qnh 1008") || !strings.Contains(said, "my mistake, correction, QNH 998") {
		t.Error(said)
	}
	// Never in an emergency.
	e.Slips = true
	for range 400 {
		if s := e.Slip(p, "Colt 1-1, go around, runway 13."); strings.Contains(s, "correction") {
			t.Fatal(s)
		}
	}
	n := 0
	for range 400 {
		if s := e.Slip(p, "Colt 1-1, runway 13, line up."); strings.Contains(s, "correction") {
			n++
		}
	}
	if n != 1 {
		t.Error("at most one mistake every 6 minutes:", n)
	}
}

func TestShiftChange(t *testing.T) {
	r := simkit.NewRig(t, "inbound")
	r.E.Relief = true
	r.Hear("Batumi Tower, Colt 1-1, request airfield information")
	r.Run(3)
	v := r.E.SeatVoice(r.P)
	r.E.Air.Shifts[desk.SeatKey(r.E.State, r.P.Svc)].At = r.Now
	r.Until(60, "shift change", r.Said("new controller on this frequency"))
	if r.E.SeatVoice(r.P) == v {
		t.Error("the voice did not change")
	}
}
