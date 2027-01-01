package app

import (
	"strings"
	"testing"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/traffic"
)

// A bomb dropped after a change of runway still belongs to the aircraft that dropped it.
func TestShooterOtherRunway(t *testing.T) {
	a := newApp(t.TempDir())
	f := geo.FieldNamed("Golfe Persique", "Al Dhafra")
	a.E.SetField(f)
	now := time.Now()
	lat, lon := f.Geo(geo.Vec{X: 20000, Y: 5000})
	drop := func(id string) string {
		a.E.Tr.SetOwn(traffic.Obs{ID: "1", Type: "FA-18C_hornet", Lat: lat, Lon: lon, AltM: 2000, AGLm: 1400}, now)
		a.Scores.Shots(dcs.ExportMsg{K: "b", L: [][]any{{id, "weapons.bombs.Mk_82", lat, lon, 1999.0, 600.0}}}, now)
		return a.Scores.Fire.Shots[id].By
	}
	if by := drop("5"); by != "own" {
		t.Fatalf("dropped by %q", by)
	}
	s := f.Strips[1]
	if a.E.Strips.SetStrip(s); a.E.F != s || s.Local(f.Geo(geo.Vec{})).Len() < 1000 {
		t.Fatal("runway not changed, or too close to the first one to tell")
	}
	if by := drop("6"); by != "own" {
		t.Errorf("after the change of runway, dropped by %q", by)
	}
}

// A missile that passes by does not point at you because Ogma follows another airfield.
func TestMissileOtherField(t *testing.T) {
	a := newApp(t.TempDir())
	a.Cfg.Trainer = true
	old, f := geo.Batumi, geo.FieldNamed("Caucase", "Kutaisi")
	now := time.Now()
	me := geo.Vec{X: 30000, Y: 20000}
	lat, lon := old.Geo(me)
	a.E.Tr.SetOwn(traffic.Obs{ID: "1", Type: "FA-18C_hornet", Lat: lat, Lon: lon, AltM: 5000, AGLm: 4900}, now)
	// The change of airfield moves every position this way: the missile is on that line,
	// but flies 40 degrees off it.
	way := old.Local(f.Geo(geo.Vec{})).Mul(-1).Hdg()
	at := me.Add(geo.DirVec(way).Mul(-15000))
	for i := range 12 {
		if i == 8 {
			if a.E.SetField(f); a.E.F != f {
				t.Fatal("airfield not changed")
			}
		}
		now = now.Add(100 * time.Millisecond)
		a.E.Tr.Own.Seen = now
		at = at.Add(geo.DirVec(way + 40).Mul(80))
		la, lo := old.Geo(at)
		a.Wingmates.Missiles(dcs.ExportMsg{L: [][]any{{"9", "R-27", la, lo, 5000.0, 0.0, 4.0}}}, now)
	}
	for _, x := range a.Log {
		if strings.Contains(x.Text, "issile") {
			t.Error("false warning: ", x.Text)
		}
	}
}
