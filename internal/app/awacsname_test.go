package app

import (
	"testing"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/station"
)

func TestAwacsName(t *testing.T) {
	for s, w := range map[string]string{"overlord 1-1": "Overlord", " Darkstar11": "Darkstar", "dark  STAR": "Dark Star", "123": "", "<b>": "B", "Éclair": "Eclair"} {
		if x := desk.AwacsWord(s); x != w {
			t.Errorf("%q : %q", s, x)
		}
	}
	a := newApp(t.TempDir())
	a.Cfg.Source = "dcs"
	a.Boards.OnAwacs(dcs.ExportMsg{K: "a", Text: "Overlord"})
	e := a.E
	if e.SideName(station.Awacs) != "Overlord" {
		t.Fatal(e.Awacs)
	}
	for _, s := range []string{"Overlord, Colt 1-1, request tasking", "Magic, Colt 1-1, picture"} {
		if x := e.Addressed(s); x != station.Awacs {
			t.Error(s, x)
		}
	}
	a.Cfg.Awacs = "Sentinel" // written by the pilot: takes precedence over the mission
	a.Boards.SetAwacs()
	if e.SideName(station.Awacs) != "Sentinel" || e.Addressed("Sentinel, Colt 1-1, picture") != station.Awacs {
		t.Error(e.Awacs)
	}
	a.Cfg.Awacs = ""
	a.Boards.StaleAwacs(time.Now().Add(time.Minute))
	if e.SideName(station.Awacs) != "Magic" {
		t.Error("mission ended", e.Awacs)
	}
}
