package main

import (
	"strings"
	"testing"
	"time"
)

// Ramat David est sur Syrie et sur Sinaï, avec des fréquences différentes.
func TestTheatre(t *testing.T) {
	sy, si := fieldNamed("Syrie", "Ramat David"), fieldNamed("Sinaï", "Ramat David")
	setup := func() (*App, func(...float64) string) {
		a := newApp(t.TempDir())
		a.cfg.Source, a.cfg.RealFreq, a.e.Slips = "dcs", true, false
		r := [][]float64{}
		a.onExport(exportMsg{K: "o", ID: "1", Type: "F-16C_50", Lat: sy.Lat, Lon: sy.Lon, R: &r})
		a.radios, a.radiosAt, a.radioSrc = nil, time.Now(), "SRS"
		return a, func(l ...float64) string {
			a.radios = nil
			for _, x := range l {
				a.radios = append(a.radios, cockpitRadio{Name: "COM1", MHz: x, On: true})
			}
			a.mu.Lock()
			defer a.mu.Unlock()
			_, _, why := a.keyRadio(1)
			return why
		}
	}

	// Rien ne dit la carte : la fréquence appelée départage.
	a, call := setup()
	a.e.SetField(si)
	if why := call(118.8); why != "" || !isAt(a, sy) {
		t.Fatal(why, a.e.F.Map)
	}
	a.e.Follow()
	if !isAt(a, sy) {
		t.Error("revenu sur", a.e.F.Map)
	}
	// Et dans l'autre sens, après un changement de mission.
	if why := call(118.2); why != "" || !isAt(a, si) {
		t.Error(why, a.e.F.Map)
	}

	// DCS nomme la carte : elle s'impose, même en contact.
	a, call = setup()
	a.e.SetField(si)
	a.own().contacted, a.own().Phase = true, phTaxi
	a.onOverlay(exportMsg{K: "t", Text: "Syria"})
	if !a.e.Follow() || !isAt(a, sy) {
		t.Error("carte de DCS ignorée")
	}
	if why := call(118.2); !strings.Contains(why, "carte Syrie : Sol 118.8") || !isAt(a, sy) {
		t.Error(why)
	}
	a.onOverlay(exportMsg{K: "t", Text: ""}) // mission illisible : seulement un indice
	if a.e.Theatre.Sure || a.e.Theatre.Map != "Syrie" {
		t.Error(a.e.Theatre)
	}
	a.onOverlay(exportMsg{K: "t", Text: "Caucasus"}) // position restée sur l'ancienne carte
	a.e.Follow()
	if !isAt(a, sy) {
		t.Error("position ignorée :", a.e.F.Name)
	}

	// Terrain choisi à la main : le message dit quoi faire.
	a, call = setup()
	a.cfg.Field = "Sinaï|Ramat David"
	a.e.SetField(si)
	if why := call(118.8); !strings.Contains(why, "carte Sinaï") || !strings.Contains(why, "sur la carte Syrie : remets le terrain sur Automatique") {
		t.Error(why)
	}
	a.onOverlay(exportMsg{K: "t", Text: "Syria"})
	if a.cfg.Field != "" {
		t.Error("terrain d'une autre carte gardé")
	}

	// Sans indice : la carte Syrie, puis celle où l'on est déjà.
	if f, _ := nearestMap(si.Lat, si.Lon, "", ""); f != sy {
		t.Error(f.Map)
	}
	if f, _ := nearestMap(si.Lat, si.Lon, "", "Sinaï"); f != si {
		t.Error(f.Map)
	}
	for dcs, m := range theatres {
		if fieldNames := func() (n int) {
			for _, f := range fields {
				if f.Map == m {
					n++
				}
			}
			return
		}(); fieldNames == 0 {
			t.Error("carte sans terrain :", dcs, m)
		}
	}
}

// Entre amis, l'Ogma qui contrôle plaçait l'ami sur l'autre carte : « aucune
// station sur 118.800 » à Ramat David, le 27/12/2026.
func TestTheatreSeats(t *testing.T) {
	sy, si := fieldNamed("Syrie", "Ramat David"), fieldNamed("Sinaï", "Ramat David")
	for _, c := range []struct {
		name   string
		host   *Airfield
		dcs    string
		manual bool
	}{{"hôte sur la bonne carte", sy, "", false}, {"carte donnée par DCS", si, "Syria", false}, {"hôte sur la mauvaise carte", si, "", false}, {"hôte réglé à la main", sy, "", true}} {
		a := newApp(t.TempDir())
		a.cfg.Shared, a.cfg.Group, a.cfg.SrsAddr, a.cfg.Source = true, true, newFakeSRS(t).l.Addr().String(), "dcs"
		a.cfg.GroupCode, a.e.Slips = "ABCDE-FGHIJ", false
		a.mu.Lock()
		a.setShared()
		s := a.sh
		now := time.Now()
		a.e.SetField(c.host)
		if c.manual {
			a.cfg.Field = c.host.Map + "|" + c.host.Name
		}
		lat, lon := si.Geo(si.Center().Add(Vec{300, 200})) // plus près du repère Sinaï
		a.e.Tr.SetOwn(Obs{ID: "1", Type: "F-16C_50", Pilot: "Hôte", Lat: lat, Lon: lon, AltM: 10, AGLm: 1}, now)
		a.onTheatre(c.dcs)
		peer := srsPeer{ClientGuid: "ami", Name: "HAMMER 5-2 | ami"}
		x := s.seat(peer)
		x.eng.Slips, x.talked = false, now
		x.eng.SetField(si) // comme avant la correction
		x.eng.Tr.SetOwn(Obs{ID: "2", Type: "Su-25", Pilot: "ami", Lat: lat, Lon: lon, AltM: 10, AGLm: 1}, now)
		if c.name != "hôte sur la mauvaise carte" {
			if !c.manual {
				a.e.Follow()
			}
			s.tick(now)
			if x.eng.F != sy {
				t.Error(c.name, ": ami resté sur", x.eng.F.Map)
			}
		}
		if why := s.said(peer, "Ramat David Ground, Hammer 5-2, request taxi", "groupe", []float64{118.8}, tuning{}, "", nil); why != "" {
			t.Error(c.name, ":", why)
		}
		if x.eng.F != sy || !isAt(a, sy) {
			t.Error(c.name, ": cartes", x.eng.F.Map, a.e.F.Map)
		}
		if p := x.eng.Pilots["own"]; !strings.Contains(p.last, "taxi") {
			t.Errorf("%s : réponse %q", c.name, p.last)
		}
		a.cfg.Shared = false
		a.setShared()
		a.mu.Unlock()
	}
}

// isAt compare le terrain, quelle que soit la piste en service.
func isAt(a *App, f *Airfield) bool { return a.e.F.Map == f.Map && a.e.F.Name == f.Name }
