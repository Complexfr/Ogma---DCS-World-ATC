package main

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestExercise(t *testing.T) {
	a := &App{dir: t.TempDir(), e: newEngine(batumi), sim: newSim(batumi), speech: make(chan speech, 50)}
	a.cfg = Config{Callsign: "Colt 1-1", Source: "sim", Moods: true}
	a.e.Pilot("own", "Colt 1-1")
	a.e.Out = func(p *Pilot, s string) { t.Log(s) }
	a.e.Grade = func(p *Pilot, g Grade) { a.run.n, a.run.sum = a.run.n+1, a.run.sum+g.Score }
	now := time.Now()
	a.e.Now = func() time.Time { return now }
	a.e.Did = map[string]bool{}
	i := 1 // tour de piste
	a.run = &Run{ex: &exercises[i], done: map[string]bool{}, start: now}
	a.sim.Place("downwind")
	say := map[int]string{3: "Batumi Tower, Colt 1-1, downwind runway 13, touch down full stop", 45: "Colt 1-1, final runway 13, full stop"}
	for s := 0; s < 500 && !a.run.over; s++ {
		for k := 0; k < 4; k++ {
			now = now.Add(250 * time.Millisecond)
			a.sim.Step(0.25, a.e.Pilots["own"])
			a.sim.Feed(a.e, now)
		}
		a.e.Tick()
		if x := say[s]; x != "" {
			a.e.Hear(a.e.Pilots["own"], x)
		}
		a.watchExercise(now)
	}
	t.Log(a.run.Result, a.run.done)
	if !a.run.over || a.run.Score < 8 {
		t.Error("exercice non terminé")
	}
	for _, x := range exercises { // situations de départ valables
		a.sim.Place(x.Place)
		a.sim.Scenario(x.Traffic)
	}
}

func TestBoard(t *testing.T) {
	for _, n := range [][2]string{{"Nevada", "Nellis"}, {"Caucase", "Batumi"}, {"Sinaï", "Hatzerim"}} {
		b, err := newEngine(fieldNamed(n[0], n[1])).board()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := png.Decode(bytes.NewReader(b)); err != nil {
			t.Fatal(err)
		}
		if os.Getenv("OGMA_OUT") != "" {
			os.WriteFile(os.Getenv("OGMA_OUT")+"/"+n[1]+".png", b, 0o644)
		}
	}
}

// Plusieurs planches : les anciennes d'Ogma partent, les fichiers des autres restent.
func TestBoards(t *testing.T) {
	d := t.TempDir()
	k := boardDir(d)
	os.MkdirAll(filepath.Join(k, "FA-18C_hornet"), 0o755)
	others := []string{"01-carte.png", "Ogma-codes.png", "Ogma perso.png", "Ogma-1-x.png", "ogma.png.bak"}
	for _, n := range append([]string{"Ogma.png", "Ogma-07-kutaisi.png"}, others...) {
		os.WriteFile(filepath.Join(k, n), []byte("x"), 0o644)
	}
	l := []*Airfield{fieldNamed("Caucase", "Senaki"), batumi}
	if l[0] == nil {
		t.Fatal("Senaki introuvable")
	}
	if err := writeBoards(l, []string{d}); err != nil {
		t.Fatal(err)
	}
	if g := strings.Join(boardsIn(d), " "); g != "Ogma-01-senaki.png Ogma-02-batumi.png" {
		t.Error(g)
	}
	if n, err := removeBoards(d, nil); n != 2 || err != nil {
		t.Error(n, err)
	}
	for _, n := range others {
		if _, err := os.Stat(filepath.Join(k, n)); err != nil {
			t.Error(n, "a disparu")
		}
	}
	for i, f := range fields { // tous les noms donnent un fichier reconnu
		if !ogmaBoard.MatchString(boardName(i%boardMax, f)) {
			t.Error(boardName(i, f))
		}
	}
}
