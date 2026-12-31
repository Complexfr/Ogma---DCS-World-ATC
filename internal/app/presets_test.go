package app

import (
	"testing"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
	"ogma/internal/testkit"
	"ogma/internal/testkit/simkit"
)

func TestPresetDeal(t *testing.T) {
	r := simkit.PresetRig(t)
	b := r.E.Presets
	t.Log(b.Side, b.Mil[geo.ZoneOf[r.E.F]])
	if b.Mil[geo.ZoneOf[r.E.F]] == 0 || b.Side[station.Awacs] == 0 || b.Side[station.Marshal] == 0 {
		t.Fatal("channels not allocated")
	}
	seen := map[float64]bool{}
	for svc, f := range b.Side {
		if seen[f] || f == 305 || f == 251 || f == 260 { // 260: Batumi tower
			t.Error(svc, f)
		}
		seen[f] = true
		if got := r.E.SideListener([]float64{f}); got != svc {
			t.Errorf("%v: %s, want %s", f, got, svc)
		}
		if !atcFreq(r.E, f) {
			t.Error("unknown frequency in Shared", f)
		}
	}
	before := b.Side[station.Awacs]
	r.E.DealChannels()
	if b.Side[station.Awacs] != before {
		t.Error("unstable allocation")
	}
	for _, x := range r.E.ChannelList() {
		t.Log(x)
	}
}

func TestPresetApp(t *testing.T) {
	a := newApp(t.TempDir())
	a.cfg.Source = "dcs"
	a.e.Tr.SetOwn(traffic.Obs{ID: "1", Type: "FA-18C_hornet", Lat: geo.Batumi.Lat, Lon: geo.Batumi.Lon}, time.Now())
	yes := true
	a.onPresets(dcs.ExportMsg{K: "p", Type: "FA-18C_hornet", Own: &yes, Ch: [][]float64{testkit.HornetPresets}})
	if a.e.Presets == nil || len(a.e.ChannelList()) != 20 {
		t.Fatal("channels missing")
	}
	a.cfg.Presets = false
	a.setBook()
	if a.e.Presets != nil {
		t.Error("option has no effect")
	}
	a.cfg.Presets = true
	a.stalePresets(time.Now().Add(time.Minute))
	if a.e.Presets != nil {
		t.Error("mission over, channels kept")
	}
}
