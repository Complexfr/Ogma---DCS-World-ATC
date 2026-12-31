package app

import (
	"strings"
	"testing"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/adapter/store"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/atc/tactical"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
	"ogma/internal/testkit/simkit"
)

func TestRangeScore(t *testing.T) {
	a := newApp(t.TempDir())
	a.cfg.Source, a.plane = "dcs", "FA-18C_hornet"
	a.setPlayer("Bob")
	var out []string
	a.e.Out = func(p *model.Pilot, s string) { simkit.HeardMsg(t, p, s); out = append(out, s) }
	f := a.e.F
	c := geo.Vec{X: 20000, Y: 5000}
	lat, lon := f.Geo(c)
	a.e.Zones.NoFly = []model.NoFly{{Map: f.Map, Name: "Alpha", Lat: lat, Lon: lon, Radius: 5, Range: true}}
	a.e.SidePilot(station.Range).Ranged = true
	now := time.Now()
	drop := func(miss geo.Vec, n int) string {
		out = nil
		k := now
		for i := range 100 {
			dt := float64(i) * 0.1
			now = k.Add(time.Duration(dt*1000) * time.Millisecond)
			own := c.Add(miss).Add(geo.Vec{X: 0, Y: -2000 + 200*dt})
			la, lo := f.Geo(own)
			a.e.Tr.SetOwn(traffic.Obs{ID: "1", Type: "FA-18C_hornet", Lat: la, Lon: lo, AltM: 600, AGLm: 500}, now)
			alt := 599 - 4.905*dt*dt
			m := dcs.ExportMsg{K: "b"}
			for j := range n {
				if alt > 100 {
					bl, bo := f.Geo(own.Add(geo.Vec{X: float64(j) * 20, Y: 0}))
					m.L = append(m.L, []any{phrase.Itoa(uint32(j + 5)), "weapons.bombs.Mk_82", bl, bo, alt, 100.0})
				}
			}
			a.shots(m, now)
			a.scoreTick(now)
		}
		for range 10 {
			now = now.Add(time.Second)
			a.scoreTick(now)
		}
		return strings.Join(out, " ")
	}
	// 499 m fall: 10.09 s; the simulation stops before that, hence 9.9 s.
	s := drop(geo.Vec{X: 30, Y: 0}, 1)
	t.Log(s, a.book.L)
	if len(a.book.L) != 0 {
		t.Error("bomb scored while still in the air")
	}
	a.shots(dcs.ExportMsg{K: "b"}, now)
	a.scoreTick(now.Add(3 * time.Second))
	t.Log(out, a.book.L)
	a.book.Add(model.Score{Who: "Al", M: 3, N: 1})
	a.book.Add(model.Score{Who: "Bob", M: 40, N: 1})
	if r := a.book.Ranks(); r[0].Who != "Al" || len(r) != 2 {
		t.Errorf("ranking %+v", r)
	}
	out = nil
	a.e.HearSide(station.Range, "Range Control, Colt 1-1, say my score")
	if len(out) == 0 || !strings.Contains(out[0], "rank 2 of 2") {
		t.Error(out)
	}
	if b := tactical.LoadBook(store.DataFile(a.dir, "range.json")); len(b.L) != len(a.book.L) {
		t.Error("scores not kept")
	}
}
