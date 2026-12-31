package app

import (
	"archive/zip"
	"os"
	"path/filepath"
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
	// The mission file is read without keeping the lock.
	f := filepath.Join(t.TempDir(), "m.miz")
	o, _ := os.Create(f)
	z := zip.NewWriter(o)
	for n, s := range map[string]string{"DTC/1.dtc": `{"type":"FA-18C_hornet","name":"A","data":{"COMM":{"COMM1":{"Channel_1":{"frequency":262}}}}}`, "DTC/2.dtc": `{"type":"F-16C_50","name":"A","data":{"COMM":{"COMM1":{"Channel_1":{"frequency":263}}}}}`} {
		w, _ := z.Create(n)
		w.Write([]byte(s))
	}
	z.Close()
	o.Close()
	a.onOverlay(dcs.ExportMsg{K: "p", Type: "FA-18C_hornet", Own: &yes, Ch: [][]float64{testkit.HornetPresets}, Dtc: "A", File: f})
	if a.presets.Src != "cartouche DTC" || len(a.presets.Own[0]) != 1 || a.presets.Own[0][0] != 262 {
		t.Error("cartridge not read:", a.presets.Src, a.presets.Own)
	}
	a.onOverlay(dcs.ExportMsg{K: "p", Type: "F-16C_50", Own: &yes, Ch: [][]float64{testkit.HornetPresets}, Dtc: "A", File: f})
	if a.presets.Own[0][0] != 263 {
		t.Error("cartridge of the previous aircraft:", a.presets.Own)
	}
	a.onOverlay(dcs.ExportMsg{K: "p", Type: "FA-18C_hornet", Own: &yes, Ch: [][]float64{testkit.HornetPresets}})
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
