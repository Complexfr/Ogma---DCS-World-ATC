package atc_test

import (
	"math"
	"strings"
	"testing"

	"ogma/internal/domain/atc"
	"ogma/internal/domain/french"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
)

func TestLocal(t *testing.T) {
	f := geo.FieldNamed("Nevada", "Nellis")
	if f.CircuitFt != 3500 || f.ArrCalm != "21R" || len(f.Points) != 4 || len(f.Locals) != 8 {
		t.Fatal(f.CircuitFt, f.ArrCalm, f.Points, len(f.Locals))
	}
	for _, p := range f.Locals {
		if p.Report != "" && f.Point(strings.ToLower(p.Report)) == nil {
			t.Error("unknown point:", p.Report)
		}
	}
	defer func() {
		for _, p := range f.Locals {
			french.ToFrench(p.Text, "", func(x string) { t.Errorf("no French: %q", x) })
		}
	}()
	try := func(b *bot, say string, want ...string) {
		t.Helper()
		n := len(b.log)
		b.e.Hear(b.p(), say)
		got := strings.Join(b.log[n:], "\n")
		for _, w := range want {
			if !strings.Contains(got, w) {
				t.Errorf("%q: %q without %q", say, got, w)
			}
		}
		if len(want) == 0 && got != "" {
			t.Errorf("%q: %q, want silence", say, got)
		}
	}
	b := newBot(f, "parking", "F-16C_50")
	try(b, "Nellis Ground, Colt 1-1, what departures are available", "runway 21R in use", "FYTTR or DREAM or CRAIG")
	try(b, "Nellis Ground, Colt 1-1, request flex departure", "unable FLEX departure, runway 21R in use", "DREAM")
	try(b, "Nellis Ground, Colt 1-1, request taxi, dream departure", "DREAM departure approved runway 21R", "heading 300", "taxi to")
	b = newBot(f, "parking", "F-16C_50")
	try(b, "Nellis Ground, Colt 1-1, request fighter departure", "FYTTR departure approved", "radial 269 outbound")
	try(b, "FYTTR departure approved runway 21 right, runway heading until past the golf course, Colt 1-1")
	b = newBot(f, "hold", "F-16C_50")
	b.p().Rwy = "21R"
	try(b, "Nellis Tower, Colt 1-1, holding short runway 21 right, ready for immediate departure, craig departure", "cleared for takeoff, CRAIG departure")

	b = newBot(f, "far", "F-16C_50")
	try(b, "Nellis Approach, Colt 1-1, request strike recovery", "STRYK recovery approved runway 21R", "report point Apex", "4500 feet")
	try(b, "STRYK recovery approved, wilco report apex, Colt 1-1")
	if !b.p().Overhead || b.p().Via != "apex" {
		t.Error("recovery not set up:", b.p().Overhead, b.p().Via)
	}
	b.s.Own.Pos = b.e.F.Point("apex").Pos
	b.run(2)
	try(b, "Nellis Approach, Colt 1-1, Apex", "overhead approach approved runway 21R", "3500 feet")

	// A 9-knot tailwind on 21: keep it; at 12, change.
	for kt, want := range map[float64]string{9: "21R", 12: "03L"} {
		e := atc.New(f)
		e.WindOK, e.WindDir, e.WindKt = true, math.Mod(f.RwyHdg("03L")-f.MagVar+360, 360), kt
		if a, _ := e.Runways(); a != want {
			t.Error(kt, "knots:", a)
		}
	}
	for _, p := range []string{"Batumi"} {
		if _, _, ok := nlu.LocalAsk(geo.FieldNamed("Caucase", p), "request flex departure"); ok {
			t.Error("Nellis departure at", p)
		}
	}
}
