package atc

import (
	"strings"
	"testing"
	"time"

	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
)

func TestReadbackText(t *testing.T) {
	for in, want := range map[string]string{
		"taxi to holding point Delta, runway 31, QNH 1013, contact Batumi Tower on 131.0": "taxi to holding point Delta, runway 31, QNH 1013, Batumi Tower on 131.0",
		"runway 31, wind calm, cleared for takeoff":                                       "runway 31, cleared for takeoff",
		"turn left heading 250, descend 3000 feet":                                        "turn left heading 250, descend 3000 feet",
		"squawk 4321 ident":           "squawk 4321 ident",
		"good day, pass your message": "",
	} {
		if g := model.ReadbackText(in); g != want {
			t.Errorf("%q : %q", in, g)
		}
	}
}

func TestGrade(t *testing.T) {
	e := New(geo.Batumi)
	p := e.Pilot("own", "Colt 1-1")
	p.Greeted = true
	var g model.Grade
	e.Grade = func(_ *model.Pilot, x model.Grade) { g = x }
	try := func(text string, score int, key string) {
		t.Helper()
		e.Hear(p, text)
		if g.Score != score || key != "" && !strings.Contains(strings.Join(g.Keys, " "), key) {
			t.Errorf("%q : %+v", text, g)
		}
	}
	try("Batumi Ground, Colt 1-1, request taxi", 10, "")
	try("Colt 1-1", 6, "collationnement")
	p.LastKind = ""
	try("please can I taxi", 5, "indicatif")
	p.Last, p.LastKind, p.LastAt = "turn left heading 250, descend 3000 feet", "vector", time.Now()
	try("left heading two five zero, descend three thousand, Colt 1-1", 10, "")
}

func TestAtis(t *testing.T) {
	e := New(geo.Batumi)
	e.WindOK, e.WindDir, e.WindKt, e.QNH = true, 300, 6, 1013
	l, s := e.CurrentAtis()
	if !strings.Contains(s, "Batumi information "+l+". Landing runway 13") || !strings.Contains(s, "QNH 1013") {
		t.Fatal(s)
	}
	t.Log(s)
	e.QNH = 1013.2
	if x, _ := e.CurrentAtis(); x != l {
		t.Fatal("letter changed for no reason")
	}
	e.QNH = 1009
	x, _ := e.CurrentAtis()
	if x == l {
		t.Fatal("letter unchanged")
	}
	p := e.Pilot("own", "Colt 1-1")
	var out string
	e.Out = func(_ *model.Pilot, s string) { out = s }
	e.Hear(p, "Batumi Ground, Colt 1-1, request taxi, information "+l)
	if !strings.Contains(out, "information "+x+" is now current") || !strings.Contains(out, "taxi to") {
		t.Fatal(out)
	}
	p.Greeted = false
	e.Hear(p, "Batumi Ground, Colt 1-1, with information "+x+", request taxi")
	if !strings.Contains(out, "information "+x+" correct") {
		t.Fatal(out)
	}
}
