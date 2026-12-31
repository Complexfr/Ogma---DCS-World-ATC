package atc

import (
	"math"
	"testing"
	"time"

	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/atc/tower"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

func TestBombedRunway(t *testing.T) {
	e := New(geo.Batumi)
	mid := geo.Batumi.Center()
	if e.Bombed(mid.Add(geo.Vec{X: 0, Y: 900}).Add(geo.Vec{X: 900, Y: 0}), geo.Batumi) || e.Shut(geo.Batumi) != nil {
		t.Error("a bomb that misses must not close anything")
	}
	if !e.Bombed(mid, geo.Batumi) || e.Shut(geo.Batumi) == nil {
		t.Error("a bomb on the runway closes it")
	}
	for n, want := range map[string]bool{"weapons.bombs.Mk_82": true, "GBU_12": true, "FAB_250": true, "AIM_120C": false, "HYDRA_70_M151": false, "weapons.shells.M61": false} {
		if tower.ReBomb.MatchString(n) != want {
			t.Error(n)
		}
	}
}

func TestReach(t *testing.T) {
	e := New(geo.Batumi)
	e.Range, e.OnAir = true, true
	at := func(d, alt float64, hdg float64) float64 {
		lat, lon := geo.Batumi.Geo(geo.Batumi.Center().Add(geo.DirVec(hdg).Mul(d * geo.Nm)))
		e.Tr.Own = nil
		e.Tr.SetOwn(traffic.Obs{ID: "1", Type: "F-16C_50", Lat: lat, Lon: lon, AltM: alt * geo.Ft, AGLm: 500}, time.Now())
		return e.Signal(station.Tower)
	}
	if q := at(5, 300, 300); q != 1 {
		t.Error("near the airfield:", q)
	}
	if q := at(60, 20000, 300); q != 1 {
		t.Error("60 miles out at sea, high:", q)
	}
	if q := at(70, 300, 300); q != 0 {
		t.Error("70 miles out at sea, low:", q)
	}
	if q := at(60, 7000, 120); q > 0.6 {
		t.Error("behind the mountains:", q)
	}
	said := ""
	e.Out = func(p *model.Pilot, s string) { said = s }
	lost := false
	e.Lost = func(*model.Pilot) { lost = true }
	at(70, 300, 300)
	p := e.Pilot("own", "Colt 1-1")
	if why := e.Receive(p, "Batumi Tower, Colt 1-1, radio check", geo.Batumi.Freqs(station.Tower)[:1]); why != desk.TooFar || said != "" {
		t.Error(why, said)
	}
	p.Svc = station.Tower
	if e.Say(p, "", "", "test"); said != "" || !lost {
		t.Error("reply heard out of range")
	}
	x := make([]float32, 8000)
	for i, v := range desk.Weaken(x, 8000, 0.2, 1) {
		if math.Abs(float64(v)) > 0.2 {
			t.Fatal("noise too loud", i, v)
		}
	}
}
