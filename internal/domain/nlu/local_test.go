package nlu

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"ogma/assets"
	"ogma/internal/config"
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
	circuit, tail, points, calm := f.CircuitFt, f.TailMax, len(f.Points), f.ArrCalm
	for _, line := range []string{
		"circuit 300", "circuit -5", "circuit abc", "circuit 90000", "tail NaN", "tail +Inf", "tail 80", "tail -3", "calm 99", "calm",
		"point Far = 10 10", "point Bad = NaN NaN", "point = 36 -115", "dep X", "rec X = x | 21 | Apex", "hold 5",
		"dep X = | 99 | climb", "dep X = | 2 | climb", "calm 2", "dep X = | 21R | | climb", "dep X = | 21 | ", "rec X = | 21 | Apex | ",
	} {
		if bad := UseLocal("[Nevada | Nellis]\n" + line + "\n"); len(bad) != 1 || !strings.Contains(bad[0], "line 2") {
			t.Errorf("%q: %v", line, bad)
		}
	}
	if f.CircuitFt != circuit || f.TailMax != tail || len(f.Points) != points || f.ArrCalm != calm {
		t.Errorf("circuit %d, tail %.0f, %d points, calm %s", f.CircuitFt, f.TailMax, len(f.Points), f.ArrCalm)
	}
	if bad := UseLocal("\ufeff[Nevada | Nellis]\r\ncalm 21\r\n"); len(bad) != 0 { // written by Notepad
		t.Error(bad)
	}
	if bad := UseLocal("[Nevada | Nelis]\ncalm 21\n"); len(bad) != 1 {
		t.Error("unknown airfield:", bad)
	}
}

// A file within the limit of a share, made of the same procedure again and again, was too large
// for one expression: Ogma stopped at every start.
func TestProceduresHuge(t *testing.T) {
	f := geo.FieldNamed("Caucase", "Batumi")
	keepField(t, f)
	for _, line := range []string{"dep north = north | 13 | climb\n", "dep north = north, %d | 13 | climb\n", "dep p%d = | 13 | climb\n"} {
		var b strings.Builder
		b.WriteString("[Caucase | Batumi]\n")
		for i := 0; b.Len() < 127<<10; i++ {
			b.WriteString(strings.ReplaceAll(line, "%d", strconv.Itoa(i)))
		}
		start := time.Now()
		UseLocal(b.String())
		if d := time.Since(start); d > 5*time.Second {
			t.Errorf("%q: %v", line, d)
		}
		if len(f.Locals) != config.Procedures.Most {
			t.Errorf("%q: %d procedures", line, len(f.Locals))
		}
	}
}

// A refused line never takes away what worked before.
func TestProceduresKept(t *testing.T) {
	f := geo.FieldNamed("Nevada", "Nellis")
	keepField(t, f)
	n, tail := len(f.Locals), f.TailMax
	for _, x := range []string{"tail NaN", "calm 99\ntail 99", "calm 21\ntail 99\ndep X = | 99 | climb"} {
		UseLocal("[Nevada | Nellis]\n" + x + "\n")
		if len(f.Locals) != n || f.TailMax != tail || n == 0 || tail == 0 {
			t.Errorf("%q: %d procedures, tail %.0f", x, len(f.Locals), f.TailMax)
		}
	}
	for _, x := range []string{"tail 0\ntail NaN", "tail NaN\ntail 0"} { // zero is a value
		f.TailMax = tail
		if UseLocal("[Nevada | Nellis]\ndep X = | 21L | climb\n" + x + "\n"); f.TailMax != 0 || len(f.Locals) != 1 {
			t.Errorf("%q: %d procedures, tail %.0f", x, len(f.Locals), f.TailMax)
		}
	}
	UseLocal("[Nevada | Nellis]\ncalm 21\n") // as before: a section replaces the procedures
	if len(f.Locals) != 0 || f.TailMax != 0 {
		t.Errorf("%d procedures, tail %.0f", len(f.Locals), f.TailMax)
	}
}

// A recovery by a point that does not exist still works, and the log says so.
func TestProceduresPoint(t *testing.T) {
	for text, want := range map[string]int{
		"rec A = | 21 | Apex | descend": 0, "rec A = | 21 | Nowhere | descend": 1, "rec A = | 21 | | descend": 0,
		"rec A = | 21 | New | descend\npoint New = 36.3 -115": 0, "rec A = | 21 | Apex | descend\npoint New = 36.3 -115": 1,
		"rec A = | 21 | New | descend\n[Nevada | Nellis]\npoint New = 36.3 -115": 0, "rec A = | 21 | Apex | descend\n[Nevada | Nellis]\npoint New = 36.3 -115": 1,
	} {
		l, bad := ParseLocal("[Nevada | Nellis]\n" + text)
		if len(bad) != want || len(l[0].procs) != 1 {
			t.Errorf("%q: %v, %d procedures", text, bad, len(l[0].procs))
		}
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
