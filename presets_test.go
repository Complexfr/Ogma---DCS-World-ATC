package main

import (
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Default F/A-18C channels in the DCS editor.
var hornetPresets = []float64{305, 264, 265, 256, 254, 250, 270, 257, 255, 262, 259, 268, 269, 260, 263, 261, 267, 251, 253, 266}

func presetRig(t *testing.T) *rig {
	r := newRig(t, "ramp")
	r.e.Tr.Own.Type = "FA-18C_hornet"
	r.e.Presets = &presetBook{At: r.now, Own: [][]float64{hornetPresets, hornetPresets}, Type: "FA-18C_hornet", Busy: []float64{305, 251}}
	r.e.dealChannels()
	return r
}

func TestPresetDeal(t *testing.T) {
	r := presetRig(t)
	b := r.e.Presets
	t.Log(b.Side, b.Mil[zoneOf[r.e.F]])
	if b.Mil[zoneOf[r.e.F]] == 0 || b.Side[svcAwacs] == 0 || b.Side[svcMarshal] == 0 {
		t.Fatal("channels not allocated")
	}
	seen := map[float64]bool{}
	for svc, f := range b.Side {
		if seen[f] || f == 305 || f == 251 || f == 260 { // 260: Batumi tower
			t.Error(svc, f)
		}
		seen[f] = true
		if got := r.e.sideListener([]float64{f}); got != svc {
			t.Errorf("%v: %s, want %s", f, got, svc)
		}
		if !atcFreq(r.e, f) {
			t.Error("unknown frequency in Shared", f)
		}
	}
	before := b.Side[svcAwacs]
	r.e.dealChannels()
	if b.Side[svcAwacs] != before {
		t.Error("unstable allocation")
	}
	for _, x := range r.e.channelList() {
		t.Log(x)
	}
}

func TestPresetContact(t *testing.T) {
	r := presetRig(t)
	for _, svc := range []string{svcGround, svcTower, svcApproach, svcCivil} { // never with a civil controller
		p := &Pilot{Svc: svc}
		if s := r.e.on(p, svcMilitary); strings.Contains(s, "channel") || !strings.Contains(s, " on ") {
			t.Error(svc, s)
		}
	}
	p := r.e.sidePilot(svcAwacs)
	p.Svc = svcAwacs
	s := r.e.boatOn(p, svcMarshal)
	if !strings.HasPrefix(s, "contact Marshal, push channel ") {
		t.Fatal(s)
	}
	n := r.e.push.ch
	if f := hornetPresets[n-1]; f != r.e.Presets.Side[svcMarshal] {
		t.Error(n, f)
	}
	if fr := toFrench("Colt 1-1, "+s+".", "Colt 1-1", nil); !strings.Contains(fr, "contactez Marshal, passez canal ") {
		t.Error(fr)
	}
	// Readback: silence. Wrong number: correction.
	r.last = ""
	for _, x := range []string{"push channel " + spellDigits(fmt.Sprint(n)) + ", Colt 1-1", fmt.Sprintf("channel %d, Colt 1-1", n)} {
		if r.e.HearSide(svcAwacs, x); r.last != "" {
			t.Error(x, r.last)
		}
	}
	r.e.HearSide(svcAwacs, "pushing channel 1, Colt 1-1")
	r.want("negative, contact Marshal, push channel ")
	// The channel is wrong: the frequency, and never that channel again.
	r.e.HearSide(svcAwacs, "Colt 1-1, wrong preset, say frequency")
	r.want("contact Marshal on 2")
	if s := r.e.boatOn(p, svcMarshal); strings.Contains(s, "channel") {
		t.Error("wrong channel given again", s)
	}
}

func TestPresetWords(t *testing.T) {
	r := presetRig(t)
	p := r.e.sidePilot(svcAwacs)
	for s, fr := range map[string]bool{"negative preset": false, "I don't have that preset": false, "channel five is not good": false, "the preset is wrong": false, "say frequency": false,
		"what's the frequency for Marshal": false, "give me the frequency": false, "unable channel, request the frequency": false, "channel 5 is incorrect": false,
		"le preset n'est pas bon": true, "mauvais canal, donnez-moi la fréquence": true, "quelle est la fréquence": true, "le canal est faux": true, "je n'ai pas ce canal": true} {
		p.Svc, r.e.badCh = svcAwacs, nil
		r.e.boatOn(p, svcMarshal)
		raw := ""
		if fr {
			raw = s
			s = fromFrench(s)
		}
		var q Parsed
		r.last = ""
		if !r.e.presetTalk(p, normalize(s, "Colt 1-1", batumi, &q), s, raw) || !strings.Contains(r.last, "contact Marshal on ") {
			t.Errorf("%q %q : %q", raw, s, r.last)
		}
	}
	r.e.boatOn(p, svcMarshal)
	for _, s := range []string{"request bogey dope", "say TACAN channel", "Magic, Colt 1-1, picture", "inbound for landing", "leaving your frequency", "commencing", "no joy"} {
		var q Parsed
		if r.e.presetTalk(p, normalize(s, "Colt 1-1", batumi, &q), s, "") {
			t.Error("taken for a reply about the channel:", s)
		}
	}
}

func TestSaidChannel(t *testing.T) {
	for s, n := range map[string]int{"push channel niner, Colt 1-1": 9, "going channel one four Colt 1-1": 14, "channel fourteen": 14, "Switching button twenty, Colt 1-1": 20, "Channel 5, Colt one one": 5,
		"push 7": 7, "pushing tactical": 0, "Colt 1-1, pushing": 0, "contact Marshal": 0} {
		if x := saidChannel(s); x != n {
			t.Errorf("%q: %d, want %d", s, x, n)
		}
	}
	if x := saidChannel(fromFrench("je passe canal quinze, Colt 1-1")); x != 15 {
		t.Error(x, fromFrench("je passe canal quinze, Colt 1-1"))
	}
}

// From military control to approach, then from one region to another.
func TestPresetMilitary(t *testing.T) {
	r := presetRig(t)
	r.p.Svc = svcMilitary
	if s := r.e.on(r.p, svcTower); !strings.Contains(s, "contact Batumi Tower, push channel 14") {
		t.Error(s) // 260: channel 14
	}
	if s := r.e.on(r.p, svcApproach); !strings.Contains(s, "Batumi Approach on ") {
		t.Error(s)
	}
	r.e.Presets = nil
	if s := r.e.on(r.p, svcTower); !strings.Contains(s, "Batumi Tower on ") {
		t.Error("option off", s)
	}
}

// A player on another PC has the channels of their own aircraft, not the host's.
func TestPresetGuest(t *testing.T) {
	r := presetRig(t)
	r.e.Guest = true
	if r.e.presets() != nil {
		t.Error("host's channels given to a guest")
	}
	r.e.Presets.Types = map[string][][]float64{"FA-18C_hornet": {{250}}}
	if l := r.e.presets(); len(l) != 1 {
		t.Error(l)
	}
}

func TestPresetDTC(t *testing.T) {
	f := filepath.Join(t.TempDir(), "m.miz")
	o, _ := os.Create(f)
	z := zip.NewWriter(o)
	for n, b := range map[string]string{"DTC/A.dtc": `{"type":"FA-18C_hornet","name":"A","data":{"name":"A","COMM":{"COMM1":{"Channel_2":{"frequency":262,"modulation":0,"name":"AWC"},"Channel_G":{"frequency":243},"Channel_1":{"frequency":250.5}},"COMM2":{}}}}`,
		"DTC/B.dtc": `{"type":"F-16C_50","name":"B","data":{"COMM":{"COMM1":{"Channel_1":{"freq":305}}}}}`} {
		w, _ := z.Create(n)
		w.Write([]byte(b))
	}
	z.Close()
	o.Close()
	if l := dtcPresets(f, "FA-18C_hornet", []string{"A", "autre"}); len(l) != 2 || len(l[0]) != 2 || l[0][0] != 250.5 || l[0][1] != 262 {
		t.Error(l)
	}
	if l := dtcPresets(f, "F-16C_50", []string{"B"}); len(l) != 2 || l[0][0] != 305 {
		t.Error(l)
	}
	if dtcPresets(f, "F-16C_50", []string{"A"}) != nil || dtcPresets(f+"x", "F-16C_50", []string{"B"}) != nil {
		t.Error("cartridge made up")
	}
}

func TestPresetApp(t *testing.T) {
	a := newApp(t.TempDir())
	a.cfg.Source = "dcs"
	a.e.Tr.SetOwn(Obs{ID: "1", Type: "FA-18C_hornet", Lat: batumi.Lat, Lon: batumi.Lon}, time.Now())
	yes := true
	a.onPresets(exportMsg{K: "p", Type: "FA-18C_hornet", Own: &yes, Ch: [][]float64{hornetPresets}})
	if a.e.Presets == nil || len(a.e.channelList()) != 20 {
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
