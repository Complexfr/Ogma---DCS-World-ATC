package main

import (
	"strings"
	"testing"
	"time"
)

// The airfield being looked up follows the flight, and the DCS window shows the same one.
func TestLook(t *testing.T) {
	a := newApp(t.TempDir())
	a.cfg.Source, a.cfg.UI = "dcs", "fr"
	now := time.Now()
	kob, kut := fieldNamed("Caucase", "Kobuleti"), fieldNamed("Caucase", "Kutaisi")
	at := func(f *Airfield, agl float64) {
		now = now.Add(2 * time.Second)
		lat, lon := f.Geo(f.Center())
		a.e.Tr.SetOwn(Obs{ID: "1", Type: "F-16C_50", Lat: lat, Lon: lon, AltM: 20 + agl, AGLm: agl}, now)
		a.lookTick(now)
	}
	want := func(look, name string) {
		t.Helper()
		a.cfg.Look = look
		if n := a.lookF().Name; n != name {
			t.Errorf("%q: %s, want %s", look, n, name)
		}
		s := strings.Join(a.panelBody(now), "\n")
		if !strings.Contains(s, name) || !strings.Contains(s, "Tour "+mhz(a.lookF().Freqs(svcTower)[:1])) {
			t.Errorf("DCS window, %s:\n%s", name, s)
		}
	}
	want(lookDep, "Batumi") // nothing known: the airfield ATC follows
	at(kob, 1)
	want(lookDep, "Kobuleti")
	at(kut, 3000)
	want(lookDep, "Kobuleti")
	want(lookNear, "Kutaisi")
	want("Caucase|Gudauta", "Gudauta")
	want("", a.e.F.main().Name)
	if v := a.lookView(); v["id"] != "" || v["dep"] != "Kobuleti" || v["near"] != "Kutaisi" {
		t.Error(v)
	}
	at(kut, 1)
	want(lookDep, "Kutaisi")
}
