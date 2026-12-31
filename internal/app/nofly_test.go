package app

import (
	"strings"
	"testing"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/traffic"
)

// From the DCS message to the ATC order, with an L-shaped outline.
func TestMissionAreas(t *testing.T) {
	a := newApp(t.TempDir())
	a.cfg.Source = "dcs"
	f := a.e.F
	pt := func(x, y float64) [2]float64 {
		la, lo := f.Geo(geo.Vec{X: x * geo.Nm, Y: y * geo.Nm})
		return [2]float64{la, lo}
	}
	send := func(n int, name string, r float64, pts ...[2]float64) {
		c := pt(30, 30)
		if len(pts) > 0 {
			c = pts[0]
		}
		a.onArea(dcs.ExportMsg{N: n, Text: name, Lat: c[0], Lon: c[1], Radius: r, Pts: pts})
	}
	send(1, "NFZ Lima", 0, pt(20, 0), pt(40, 0), pt(40, 10), pt(30, 10), pt(30, 30), pt(20, 30))
	send(2, "script zone", 5000)
	send(3, "Range Papa", 9260)
	a.onArea(dcs.ExportMsg{N: 3, End: true})
	if len(a.e.Zones.NoFly) != 2 || a.areaText() != "zone interdite Lima, champ de tir Papa" {
		t.Fatal(a.areaText())
	}
	z := a.e.Zones.NoFly[0]
	for _, c := range []struct {
		x, y float64
		in   bool
	}{{25, 5, true}, {25, 25, true}, {35, 5, true}, {35, 20, false}, {15, 5, false}, {41, 5, false}} {
		if a.e.Zones.InZone(z, geo.Vec{X: c.x * geo.Nm, Y: c.y * geo.Nm}, 5000) != c.in {
			t.Errorf("%v,%v", c.x, c.y)
		}
	}
	if o := (&traffic.Track{Pos: geo.Vec{X: 21 * geo.Nm, Y: 15 * geo.Nm}, Trk: 90, GS: 300}); geo.AngDiff(a.e.Zones.ZoneOut(z, o), 270) != 0 {
		t.Error("exit", a.e.Zones.ZoneOut(z, o))
	}
	var said []string
	a.e.Out = func(p *model.Pilot, s string) { said = append(said, s) }
	now := time.Now()
	a.e.Now = func() time.Time { return now }
	o := &traffic.Track{ID: "1", Pos: geo.Vec{X: 12 * geo.Nm, Y: 5 * geo.Nm}, Trk: 90, GS: 300, AltFt: 5000, Seen: now}
	a.e.Tr.Own = o
	a.e.Zones.ZoneWatch(o, true)
	if len(said) != 1 || !strings.Contains(said[0], "restricted area Lima ahead, 8 miles, turn") {
		t.Fatal(said)
	}
	// Taking off from inside is not a violation.
	o.Pos, o.Ground, o.GS = geo.Vec{X: 25 * geo.Nm, Y: 5 * geo.Nm}, true, 0
	a.e.Zones.ZoneWatch(o, true)
	o.Ground, o.GS = false, 300
	now = now.Add(time.Minute)
	a.e.Zones.ZoneWatch(o, true)
	if len(said) != 1 {
		t.Error(said)
	}
	// Next mission without a zone, then option unticked.
	a.onArea(dcs.ExportMsg{N: 0, End: true})
	if len(a.e.Zones.NoFly) != 0 {
		t.Error("zones from the previous mission kept")
	}
	send(1, "NFZ", 9260)
	a.onArea(dcs.ExportMsg{N: 1, End: true})
	if a.areaText() != "zone interdite Alpha" {
		t.Error(a.areaText())
	}
	a.cfg.Areas = false
	a.apply()
	if len(a.e.Zones.NoFly) != 0 {
		t.Error("option unticked")
	}
	a.cfg.Areas = true
	a.apply()
	a.staleAreas(time.Now().Add(time.Minute))
	if len(a.e.Zones.NoFly) != 0 {
		t.Error("DCS closed")
	}
}
