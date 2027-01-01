package app

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/app/multi"
	"ogma/internal/domain/atc/desk"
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
		if !multi.AtcFreq(r.E, f) {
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
	a.Cfg.Source = "dcs"
	a.E.Tr.SetOwn(traffic.Obs{ID: "1", Type: "FA-18C_hornet", Lat: geo.Batumi.Lat, Lon: geo.Batumi.Lon}, time.Now())
	yes := true
	a.Channels.OnPresets(dcs.ExportMsg{K: "p", Type: "FA-18C_hornet", Own: &yes, Ch: [][]float64{testkit.HornetPresets}})
	if a.E.Presets == nil || len(a.E.ChannelList()) != 20 {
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
	a.Link.OnOverlay(dcs.ExportMsg{K: "p", Type: "FA-18C_hornet", Own: &yes, Ch: [][]float64{testkit.HornetPresets}, Dtc: "A", File: f})
	if a.Presets.Src != "cartouche DTC" || len(a.Presets.Own[0]) != 1 || a.Presets.Own[0][0] != 262 {
		t.Error("cartridge not read:", a.Presets.Src, a.Presets.Own)
	}
	a.Link.OnOverlay(dcs.ExportMsg{K: "p", Type: "F-16C_50", Own: &yes, Ch: [][]float64{testkit.HornetPresets}, Dtc: "A", File: f})
	if a.Presets.Own[0][0] != 263 {
		t.Error("cartridge of the previous aircraft:", a.Presets.Own)
	}
	a.Link.OnOverlay(dcs.ExportMsg{K: "p", Type: "FA-18C_hornet", Own: &yes, Ch: [][]float64{testkit.HornetPresets}})
	a.Cfg.Presets = false
	a.Channels.SetBook()
	if a.E.Presets != nil {
		t.Error("option has no effect")
	}
	a.Cfg.Presets = true
	a.Channels.StalePresets(time.Now().Add(time.Minute))
	if a.E.Presets != nil {
		t.Error("mission over, channels kept")
	}
}

// The self-announce and the flight information are in the presets of the missions made by Ogma: a
// channel that already has a use is given to nobody, or a carrier answers the pilots.
func TestPresetAlreadyUsed(t *testing.T) {
	r := simkit.NewRig(t, "far")
	z := geo.ZoneOf[r.E.F]
	r.E.Presets = &desk.PresetBook{Type: r.E.Tr.Own.Type, Own: [][]float64{{z.FreqA[0], z.FreqI[1], z.FreqC[1], 252.4, 271, 285, 268, 281}}}
	r.E.DealChannels()
	if r.E.Presets.Side[station.Awacs] == 0 {
		t.Fatal("no channel allocated")
	}
	for _, f := range []float64{z.FreqA[0], z.FreqI[1], z.FreqC[1]} {
		if svc := r.E.SideListener([]float64{f}); svc != "" {
			t.Error(f, "given to", svc)
		}
	}
	if m := r.E.Receive(r.P, "Colt 1-1, 10 miles north, inbound", z.FreqA); !strings.Contains(m, "auto-info militaire") {
		t.Error(m)
	}
}
