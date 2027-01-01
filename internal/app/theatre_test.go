package app

import (
	"strings"
	"testing"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/adapter/srs"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/traffic"
	"ogma/internal/testkit"
)

// Ramat David is on both Syria and Sinai, with different frequencies.
func TestTheatre(t *testing.T) {
	sy, si := geo.FieldNamed("Syrie", "Ramat David"), geo.FieldNamed("Sinaï", "Ramat David")
	setup := func() (*App, func(...float64) string) {
		a := newApp(t.TempDir())
		a.Cfg.Source, a.Cfg.RealFreq, a.E.Slips = "dcs", true, false
		r := [][]float64{}
		a.Link.OnExport(dcs.ExportMsg{K: "o", ID: "1", Type: "F-16C_50", Lat: sy.Lat, Lon: sy.Lon, R: &r})
		a.Sets, a.RadiosAt, a.RadioSrc = nil, time.Now(), "SRS"
		return a, func(l ...float64) string {
			a.Sets = nil
			for _, x := range l {
				a.Sets = append(a.Sets, srs.CockpitRadio{Name: "COM1", MHz: x, On: true})
			}
			a.Mu.Lock()
			defer a.Mu.Unlock()
			_, _, why := a.Voices.KeyRadio(1)
			return why
		}
	}

	// Nothing tells the map: the frequency called decides.
	a, call := setup()
	a.E.SetField(si)
	if why := call(118.8); why != "" || !isAt(a, sy) {
		t.Fatal(why, a.E.F.Map)
	}
	a.E.Vectors.Follow()
	if !isAt(a, sy) {
		t.Error("went back to", a.E.F.Map)
	}
	// And the other way round, after a mission change.
	if why := call(118.2); why != "" || !isAt(a, si) {
		t.Error(why, a.E.F.Map)
	}

	// DCS names the map: it prevails, even when in contact.
	a, call = setup()
	a.E.SetField(si)
	a.Own().Contacted, a.Own().Phase = true, model.PhTaxi
	a.Link.OnOverlay(dcs.ExportMsg{K: "t", Text: "Syria"})
	if !a.E.Vectors.Follow() || !isAt(a, sy) {
		t.Error("DCS map ignored")
	}
	if why := call(118.2); !strings.Contains(why, "carte Syrie : Sol 118.8") || !isAt(a, sy) {
		t.Error(why)
	}
	a.Link.OnOverlay(dcs.ExportMsg{K: "t", Text: ""}) // unreadable mission: only a clue
	if a.E.Theatre.Sure || a.E.Theatre.Map != "Syrie" {
		t.Error(a.E.Theatre)
	}
	a.Link.OnOverlay(dcs.ExportMsg{K: "t", Text: "Caucasus"}) // position still on the old map
	a.E.Vectors.Follow()
	if !isAt(a, sy) {
		t.Error("position ignored:", a.E.F.Name)
	}

	// Airfield chosen by hand: the message says what to do.
	a, call = setup()
	a.Cfg.Field = "Sinaï|Ramat David"
	a.E.SetField(si)
	if why := call(118.8); !strings.Contains(why, "carte Sinaï") || !strings.Contains(why, "sur la carte Syrie : remets le terrain sur Automatique") {
		t.Error(why)
	}
	a.Link.OnOverlay(dcs.ExportMsg{K: "t", Text: "Syria"})
	if a.Cfg.Field != "" {
		t.Error("airfield from another map kept")
	}

	// No clue: the Syria map, then the one we are already on.
	if f, _ := geo.NearestMap(si.Lat, si.Lon, "", ""); f != sy {
		t.Error(f.Map)
	}
	if f, _ := geo.NearestMap(si.Lat, si.Lon, "", "Sinaï"); f != si {
		t.Error(f.Map)
	}
	for _, l := range geo.Lands {
		dcs, m := l.Dcs, l.Name
		if fieldNames := func() (n int) {
			for _, f := range geo.Fields {
				if f.Map == m {
					n++
				}
			}
			return
		}(); fieldNames == 0 {
			t.Error("map without airfields:", dcs, m)
		}
	}
}

// With friends, the controlling Ogma put the friend on the other map: "no station
// on 118.800" at Ramat David, on 27/12/2026.
func TestTheatreSeats(t *testing.T) {
	sy, si := geo.FieldNamed("Syrie", "Ramat David"), geo.FieldNamed("Sinaï", "Ramat David")
	for _, c := range []struct {
		name   string
		host   *geo.Airfield
		dcs    string
		manual bool
	}{{"host on the right map", sy, "", false}, {"map given by DCS", si, "Syria", false}, {"host on the wrong map", si, "", false}, {"host set by hand", sy, "", true}} {
		a := newApp(t.TempDir())
		a.Cfg.Shared, a.Cfg.Group, a.Cfg.SrsAddr, a.Cfg.Source = true, true, testkit.NewFakeSRS(t).Addr, "dcs"
		a.Cfg.GroupCode, a.E.Slips = "ABCDE-FGHIJ", false
		a.Mu.Lock()
		a.Sharing.SetShared()
		s := a.Sharing.Sh
		now := time.Now()
		a.E.SetField(c.host)
		if c.manual {
			a.Cfg.Field = c.host.Map + "|" + c.host.Name
		}
		lat, lon := si.Geo(si.Center().Add(geo.Vec{X: 300, Y: 200})) // closer to the Sinai reference point
		a.E.Tr.SetOwn(traffic.Obs{ID: "1", Type: "F-16C_50", Pilot: "Hôte", Lat: lat, Lon: lon, AltM: 10, AGLm: 1}, now)
		a.Field.OnTheatre(c.dcs)
		peer := srs.Peer{ClientGuid: "ami", Name: "HAMMER 5-2 | ami"}
		x := s.Seat(peer)
		x.Eng.Slips, x.Talked = false, now
		x.Eng.SetField(si) // as before the fix
		x.Eng.Tr.SetOwn(traffic.Obs{ID: "2", Type: "Su-25", Pilot: "ami", Lat: lat, Lon: lon, AltM: 10, AGLm: 1}, now)
		if c.name != "host on the wrong map" {
			if !c.manual {
				a.E.Vectors.Follow()
			}
			s.Tick(now)
			if x.Eng.F != sy {
				t.Error(c.name, ": friend still on", x.Eng.F.Map)
			}
		}
		if why := s.Said(peer, "Ramat David Ground, Hammer 5-2, request taxi", "groupe", []float64{118.8}, srs.Tuning{}, "", nil); why != "" {
			t.Error(c.name, ":", why)
		}
		if x.Eng.F != sy || !isAt(a, sy) {
			t.Error(c.name, ": maps", x.Eng.F.Map, a.E.F.Map)
		}
		if p := x.Eng.Pilots["own"]; !strings.Contains(p.Last, "taxi") {
			t.Errorf("%s: reply %q", c.name, p.Last)
		}
		a.Cfg.Shared = false
		a.Sharing.SetShared()
		a.Mu.Unlock()
	}
}

// isAt compares the airfield, whatever the runway in use.
func isAt(a *App, f *geo.Airfield) bool { return a.E.F.Map == f.Map && a.E.F.Name == f.Name }
