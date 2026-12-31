package main

import (
	"strings"
	"testing"
	"time"
)

func TestAreaKind(t *testing.T) {
	for _, c := range []struct {
		name, label string
		top         int
		kind        string
	}{
		{"No Fly Zone Bravo", "Bravo", 0, "non"}, {"NOFLYZONE", "", 0, "non"}, {"NFZ-2", "2", 0, "non"}, {"NO_FLY Damascus below FL150", "Damascus", 15000, "non"},
		{"Restricted Area R-12", "R 12", 0, "non"}, {"Zone interdite Dôme", "Dome", 0, "non"}, {"ROZ Eagle", "Eagle", 0, "non"}, {"Prohibited airspace", "", 0, "non"},
		{"Bombing Range", "", 0, "tir"}, {"Range Bravo", "Bravo", 0, "tir"}, {"Champ de tir Nord", "Nord", 0, "tir"}, {"Kobuleti range", "Kobuleti", 0, "tir"},
		{"redair", "", 0, ""}, {"musique 1", "", 0, ""}, {"SA-10 range", "", 0, ""}, {"SAM range ring", "", 0, ""}, {"in range", "", 0, ""}, {"Enter range", "", 0, ""},
		{"Fly by tower", "", 0, ""}, {"fuite", "", 0, ""}, {"CONTESTED ZONE - ARIANE-1", "", 0, ""}, {"orange zone", "", 0, ""}, {"AWACS-1", "", 0, ""}, {"tirailleurs", "", 0, ""}, {"range 40 nm", "", 0, ""},
	} {
		label, top, isRange, ok := areaKind(c.name)
		kind := ""
		if ok {
			kind = map[bool]string{true: "tir", false: "non"}[isRange]
		}
		if kind != c.kind || ok && (label != c.label || top != c.top) {
			t.Errorf("%q : %q %d %q", c.name, label, top, kind)
		}
	}
}

// From the DCS message to the ATC order, with an L-shaped outline.
func TestMissionAreas(t *testing.T) {
	a := newApp(t.TempDir())
	a.cfg.Source = "dcs"
	f := a.e.F
	pt := func(x, y float64) [2]float64 { la, lo := f.Geo(Vec{x * nm, y * nm}); return [2]float64{la, lo} }
	send := func(n int, name string, r float64, pts ...[2]float64) {
		c := pt(30, 30)
		if len(pts) > 0 {
			c = pts[0]
		}
		a.onArea(exportMsg{N: n, Text: name, Lat: c[0], Lon: c[1], Radius: r, Pts: pts})
	}
	send(1, "NFZ Lima", 0, pt(20, 0), pt(40, 0), pt(40, 10), pt(30, 10), pt(30, 30), pt(20, 30))
	send(2, "script zone", 5000)
	send(3, "Range Papa", 9260)
	a.onArea(exportMsg{N: 3, End: true})
	if len(a.e.NoFly) != 2 || a.areaText() != "zone interdite Lima, champ de tir Papa" {
		t.Fatal(a.areaText())
	}
	z := a.e.NoFly[0]
	for _, c := range []struct {
		x, y float64
		in   bool
	}{{25, 5, true}, {25, 25, true}, {35, 5, true}, {35, 20, false}, {15, 5, false}, {41, 5, false}} {
		if a.e.inZone(z, Vec{c.x * nm, c.y * nm}, 5000) != c.in {
			t.Errorf("%v,%v", c.x, c.y)
		}
	}
	if o := (&Track{Pos: Vec{21 * nm, 15 * nm}, Trk: 90, GS: 300}); angDiff(a.e.zoneOut(z, o), 270) != 0 {
		t.Error("exit", a.e.zoneOut(z, o))
	}
	var said []string
	a.e.Out = func(p *Pilot, s string) { said = append(said, s) }
	now := time.Now()
	a.e.Now = func() time.Time { return now }
	o := &Track{ID: "1", Pos: Vec{12 * nm, 5 * nm}, Trk: 90, GS: 300, AltFt: 5000, Seen: now}
	a.e.Tr.Own = o
	a.e.zoneWatch(o, true)
	if len(said) != 1 || !strings.Contains(said[0], "restricted area Lima ahead, 8 miles, turn") {
		t.Fatal(said)
	}
	// Taking off from inside is not a violation.
	o.Pos, o.Ground, o.GS = Vec{25 * nm, 5 * nm}, true, 0
	a.e.zoneWatch(o, true)
	o.Ground, o.GS = false, 300
	now = now.Add(time.Minute)
	a.e.zoneWatch(o, true)
	if len(said) != 1 {
		t.Error(said)
	}
	// Next mission without a zone, then option unticked.
	a.onArea(exportMsg{N: 0, End: true})
	if len(a.e.NoFly) != 0 {
		t.Error("zones from the previous mission kept")
	}
	send(1, "NFZ", 9260)
	a.onArea(exportMsg{N: 1, End: true})
	if a.areaText() != "zone interdite Alpha" {
		t.Error(a.areaText())
	}
	a.cfg.Areas = false
	a.apply()
	if len(a.e.NoFly) != 0 {
		t.Error("option unticked")
	}
	a.cfg.Areas = true
	a.apply()
	a.staleAreas(time.Now().Add(time.Minute))
	if len(a.e.NoFly) != 0 {
		t.Error("DCS closed")
	}
}
