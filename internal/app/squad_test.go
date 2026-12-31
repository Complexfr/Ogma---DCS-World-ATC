package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ogma/internal/adapter/store"
	"ogma/internal/domain/analysis"
	"ogma/internal/domain/atc"
	"ogma/internal/domain/geo"
)

func squadApp(t *testing.T, name string) *App {
	dir := t.TempDir()
	a := &App{dir: dir, e: atc.New(geo.Batumi), cfg: defaults(), lb: analysis.LoadLogbook(store.DataFile(dir, "logbook.json")), squad: loadSquad(dir)}
	a.squad.Me = name
	return a
}

func TestSquadCard(t *testing.T) {
	now := time.Now()
	a, b := squadApp(t, "Viper"), squadApp(t, "Hawk")
	for i := 0; i < 5; i++ {
		a.lb.Add(analysis.LogEntry{At: now.Add(-time.Hour), Kind: analysis.LbVFR, Plane: "F-16C", Field: []string{"Batumi", "Kobuleti"}[i%2], Score: 8})
	}
	os.MkdirAll(store.FlightDir(a.dir), 0o755)
	for i := 0; i < 13; i++ {
		f, _ := json.Marshal(analysis.Flight{ID: "x", Said: 5, Score: map[bool]float64{true: 6, false: 8}[i < 3], Sim: false})
		os.WriteFile(filepath.Join(store.FlightDir(a.dir), "2026-12-"+string(rune('0'+i/10))+string(rune('0'+i%10))+".json"), f, 0o644)
	}
	code := a.myCard(now).code()
	if len(code) > 1200 {
		t.Error("card too long:", len(code))
	}
	if err := b.squadDo("add", "Voici ma fiche : "+code+" à plus", now); err != nil {
		t.Fatal(err)
	}
	c := b.squad.Members[0]
	if c.Name != "Viper" || c.Quals[0].Got == 0 || c.Quals[0].Done != 5 || c.Quals[1].Done != 0 || c.Flights != 13 || c.Radio != 8 || c.Before != 6 || len(c.Last) != 5 {
		t.Errorf("%+v", c)
	}
	if a.squadDo("add", code, now) == nil {
		t.Error("own card accepted")
	}
	old := a.myCard(now.Add(-time.Hour)).code()
	if b.squadDo("add", old, now) == nil {
		t.Error("older card accepted")
	}
	if b.squadDo("add", a.myCard(now.Add(time.Minute)).code(), now); len(b.squad.Members) != 1 {
		t.Error("duplicate pilot")
	}
	if l := loadSquad(b.dir); len(l.Members) != 1 || l.ID != b.squad.ID {
		t.Error("squadron not saved")
	}
	if b.squadDo("remove", c.ID, now); len(b.squad.Members) != 0 {
		t.Error("card not removed")
	}
}

// A card comes from a stranger: nothing in it is taken at face value.
func TestSquadHostile(t *testing.T) {
	now := time.Now()
	a := squadApp(t, "Viper")
	x := a.myCard(now)
	x.ID, x.Name, x.Radio, x.Flights, x.At = "0011223344556677", "<b>\x00Zed\u202e"+strings.Repeat("a", 90), 1e9, -4, 1<<60
	x.Quals = []cardQual{{Kind: analysis.LbVFR, Done: -3, Got: 1 << 60}, {Kind: "chef"}}
	x.Last = []cardTry{{Kind: "x"}, {Kind: analysis.LbIFR, Field: strings.Repeat("z", 500), Score: 99}}
	c, err := readCard(x.code(), now)
	if err != nil || len([]rune(c.Name)) > 30 || strings.ContainsAny(c.Name, "\x00\u202e") || c.Radio != 0 || c.Flights != 0 || c.At > now.Add(25*time.Hour).Unix() || len(c.Quals) != len(analysis.Qualifs) || c.Quals[0].Done != 0 || len(c.Last) != 1 || len(c.Last[0].Field) > 40 || c.Last[0].Score != 0 {
		t.Errorf("%v %+v", err, c)
	}
	x.ID = "../../x"
	for _, s := range []string{"", "bonjour", cardTag, cardTag + "AAAA", cardTag + strings.Repeat("A", 9000), x.code()} {
		if _, err := readCard(s, now); err == nil {
			t.Error("accepted:", s[:min(len(s), 40)])
		}
	}
}

// With friends, the card is only sent and kept if each of them chose to.
func TestSquadShare(t *testing.T) {
	now := time.Now()
	a, b := squadApp(t, "Viper"), squadApp(t, "Hawk")
	if a.squadCast(now) != "" {
		t.Fatal("shared without consent")
	}
	a.squadDo("share", "1", now)
	code := a.squadCast(now)
	if code == "" {
		t.Fatal("nothing is sent")
	}
	if b.squadHear("a", code, now); len(b.squad.Members) != 0 {
		t.Error("kept without consent")
	}
	b.squadDo("share", "1", now)
	if b.squadHear("a", code, now); len(b.squad.Members) != 1 {
		t.Error("card lost")
	}
	if a.squadDo("share", "0", now); a.squadCast(now) != "" {
		t.Error("still being sent")
	}
}
