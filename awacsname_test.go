package main

import (
	"strings"
	"testing"
	"time"
)

func TestAwacsName(t *testing.T) {
	for s, w := range map[string]string{"overlord 1-1": "Overlord", " Darkstar11": "Darkstar", "dark  STAR": "Dark Star", "123": "", "<b>": "B", "Éclair": "Eclair"} {
		if x := awacsWord(s); x != w {
			t.Errorf("%q : %q", s, x)
		}
	}
	a := newApp(t.TempDir())
	a.cfg.Source = "dcs"
	a.onAwacs(exportMsg{K: "a", Text: "Overlord"})
	e := a.e
	if e.sideName(svcAwacs) != "Overlord" {
		t.Fatal(e.Awacs)
	}
	for _, s := range []string{"Overlord, Colt 1-1, request tasking", "Magic, Colt 1-1, picture"} {
		if x := e.addressed(s); x != svcAwacs {
			t.Error(s, x)
		}
	}
	a.cfg.Awacs = "Sentinel" // written by the pilot: takes precedence over the mission
	a.setAwacs()
	if e.sideName(svcAwacs) != "Sentinel" || e.addressed("Sentinel, Colt 1-1, picture") != svcAwacs {
		t.Error(e.Awacs)
	}
	a.cfg.Awacs = ""
	a.staleAwacs(time.Now().Add(time.Minute))
	if e.sideName(svcAwacs) != "Magic" {
		t.Error("mission ended", e.Awacs)
	}
}

func TestAwacsSpeaks(t *testing.T) {
	r := newRig(t, "ramp")
	r.e.Awacs = "Overlord"
	r.last = ""
	if m := r.e.Receive(r.p, "Overlord, Colt 1-1, radio check", []float64{sideFreqs["Caucase"][svcAwacs][0]}); m != "" || !strings.Contains(r.last, "Overlord") || strings.Contains(r.last, "Magic") {
		t.Errorf("%q %q", m, r.last)
	}
	for _, n := range []string{"Overlord", "Wizard", "Focus", "Darkstar", "Magic"} {
		if x := phonemize(n); len(x) == 0 || len(x[0]) < 4 {
			t.Error("unpronounceable", n, x)
		}
	}
}
