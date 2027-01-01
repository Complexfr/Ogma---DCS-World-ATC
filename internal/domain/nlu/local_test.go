package nlu

import (
	"strings"
	"testing"

	"ogma/assets"
	"ogma/internal/domain/geo"
)

// keepField puts an airfield back as it was after the test.
func keepField(t *testing.T, f *geo.Airfield) {
	var l []geo.Airfield
	for _, s := range f.Strips {
		l = append(l, *s)
	}
	re := reLocal[f.Map+f.Name]
	t.Cleanup(func() {
		for i, s := range f.Strips {
			*s = l[i]
		}
		reLocal[f.Map+f.Name] = re
		nameCache.Clear()
	})
}

func TestProceduresShipped(t *testing.T) {
	if _, bad := ParseLocal(assets.Procedures); len(bad) > 0 {
		t.Error(bad)
	}
	keepField(t, geo.FieldNamed("Nevada", "Nellis"))
	if bad := UseLocal(assets.Procedures); len(bad) > 0 {
		t.Error(bad)
	}
}

// procedures.txt may come from another player: a name such as "F(X" stopped Ogma at every start.
func TestProceduresHostile(t *testing.T) {
	f := geo.FieldNamed("Caucase", "Batumi")
	keepField(t, f)
	for _, name := range []string{"F(X", "[", "a|b(", `\`, "***", "+"} {
		UseLocal("[Caucase | Batumi]\ndep " + name + " = | 13 | climb\nrec " + name + " = | 13 | north | descend\n")
	}
	UseLocal("[Caucase | Batumi]\ndep A.B = a.b | 13 | climb\n")
	if name, _, ok := LocalAsk(f, "request a.b departure"); !ok || name != "A.B" {
		t.Error("the name with a dot is lost:", name)
	}
	if name, _, _ := LocalAsk(f, "request axb departure"); name != "" {
		t.Error("a dot stands for any letter")
	}
}

// What cannot be true is refused, and said.
func TestProceduresRefused(t *testing.T) {
	f := geo.FieldNamed("Nevada", "Nellis")
	keepField(t, f)
	circuit, points, calm := f.CircuitFt, len(f.Points), f.ArrCalm
	for _, line := range []string{
		"circuit 300", "circuit -5", "circuit abc", "circuit 90000", "tail NaN", "tail +Inf", "tail 80", "tail -3", "calm 99", "calm",
		"point Far = 10 10", "point Bad = NaN NaN", "point = 36 -115", "dep X", "rec X = x | 21 | Apex", "hold 5",
	} {
		if bad := UseLocal("[Nevada | Nellis]\n" + line + "\n"); len(bad) != 1 || !strings.Contains(bad[0], "line 2") {
			t.Errorf("%q: %v", line, bad)
		}
	}
	if f.CircuitFt != circuit || f.TailMax != 0 || len(f.Points) != points || f.ArrCalm != calm {
		t.Errorf("circuit %d, tail %.0f, %d points, calm %s", f.CircuitFt, f.TailMax, len(f.Points), f.ArrCalm)
	}
	if bad := UseLocal("\ufeff[Nevada | Nellis]\r\ncalm 21\r\n"); len(bad) != 0 { // written by Notepad
		t.Error(bad)
	}
	if bad := UseLocal("[Nevada | Nelis]\ncalm 21\n"); len(bad) != 1 {
		t.Error("unknown airfield:", bad)
	}
}

func FuzzProcedures(f *testing.F) {
	f.Add(assets.Procedures)
	f.Add("[Caucase | Batumi]\ndep F(X = | 13 | climb")
	f.Fuzz(func(t *testing.T, s string) { // the airfields keep what is installed: only a panic counts
		UseLocal(s)
		LocalAsk(geo.Batumi, "request north departure")
	})
}
