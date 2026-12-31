package app

import (
	"strings"
	"testing"
	"time"

	"ogma/internal/app/cockpit"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// The airfield being looked up follows the flight, and the DCS window shows the same one.
func TestLook(t *testing.T) {
	a := newApp(t.TempDir())
	a.Cfg.Source, a.Cfg.UI = "dcs", "fr"
	now := time.Now()
	kob, kut := geo.FieldNamed("Caucase", "Kobuleti"), geo.FieldNamed("Caucase", "Kutaisi")
	at := func(f *geo.Airfield, agl float64) {
		now = now.Add(2 * time.Second)
		lat, lon := f.Geo(f.Center())
		a.E.Tr.SetOwn(traffic.Obs{ID: "1", Type: "F-16C_50", Lat: lat, Lon: lon, AltM: 20 + agl, AGLm: agl}, now)
		a.Field.LookTick(now)
	}
	want := func(look, name string) {
		t.Helper()
		a.Cfg.Look = look
		if n := a.Field.LookF().Name; n != name {
			t.Errorf("%q: %s, want %s", look, n, name)
		}
		s := strings.Join(a.Panel.PanelBody(now), "\n")
		if !strings.Contains(s, name) || !strings.Contains(s, "Tour "+station.Mhz(a.Field.LookF().Freqs(station.Tower)[:1])) {
			t.Errorf("DCS window, %s:\n%s", name, s)
		}
	}
	want(cockpit.LookDep, "Batumi") // nothing known: the airfield ATC follows
	at(kob, 1)
	want(cockpit.LookDep, "Kobuleti")
	at(kut, 3000)
	want(cockpit.LookDep, "Kobuleti")
	want(cockpit.LookNear, "Kutaisi")
	want("Caucase|Gudauta", "Gudauta")
	want("", a.E.F.Main().Name)
	if v := a.Field.LookView(); v["id"] != "" || v["dep"] != "Kobuleti" || v["near"] != "Kutaisi" {
		t.Error(v)
	}
	at(kut, 1)
	want(cockpit.LookDep, "Kutaisi")
}
