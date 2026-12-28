package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func diagApp(t *testing.T) *App {
	return &App{dir: t.TempDir(), cfg: defaults(), e: newEngine(batumi), sim: newSim(batumi), speech: make(chan speech, 50), voiceOK: "prête", mic: &Mic{}}
}

func TestDiagnose(t *testing.T) {
	now := time.Now()
	at := attempt{press: now.Add(-3 * time.Second)}
	for _, c := range []struct {
		name, main, trial string
		set               func(*App)
	}{
		{"neuf", "", "parle", func(a *App) {}},
		{"voix absentes", "voix", "parle", func(a *App) { a.voiceOK = "à télécharger" }},
		{"sans micro", "micro", "parle", func(a *App) { a.micErr = "x" }},
		{"micro muet", "micro", "raté", func(a *App) { a.last = at; a.last.empty, a.last.weak = true, true }},
		{"sans touche", "touche", "parle", func(a *App) { a.cfg.PTT = PTT{} }},
		{"trop court", "touche", "raté", func(a *App) { a.last = at; a.last.short = true }},
		{"mauvaise fréquence", "frequence", "raté", func(a *App) { a.last = at; a.last.why = "personne n'écoute 118.8" }},
		{"DCS fermé", "dcs", "parle", func(a *App) { a.cfg.Source = "dcs" }},
		{"incomprise", "phrase", "raté", func(a *App) { a.last = at; a.last.heard, a.last.missed = "banana", true }},
		{"répondu", "", "reçu", func(a *App) { a.last = at; a.last.heard, a.last.answer = "radio check", now }},
		{"collationnement", "", "attends", func(a *App) { a.last = at; a.last.heard = "roger" }},
		{"volume nul", "son", "parle", func(a *App) { a.cfg.Volume = 0 }},
		{"vieille panne", "", "raté", func(a *App) { a.last = attempt{press: now.Add(-time.Hour), why: "x"} }},
	} {
		a := diagApp(t)
		c.set(a)
		if d := a.diagnose(now); d.Main != c.main || d.Trial != c.trial {
			t.Errorf("%s : %q %q, attendu %q %q", c.name, d.Main, d.Trial, c.main, c.trial)
		}
	}
}

// L'essai radio de l'assistant, du message à la réponse.
func TestDiagnoseTrial(t *testing.T) {
	a := diagApp(t)
	a.e.Out = func(p *Pilot, s string) { a.emit(p, s) }
	a.hearVoice("Batumi Ground, Colt 1-1, radio check", "", nil, false, nil)
	if d := a.diagnose(time.Now()); d.Trial != "reçu" || d.Main != "" {
		t.Fatalf("%+v", d)
	}
}

func TestWelcomeOnce(t *testing.T) {
	a := diagApp(t)
	a.load()
	if a.cfg.Welcomed {
		t.Error("pas d'assistant au premier lancement")
	}
	os.WriteFile(filepath.Join(a.dir, "config.json"), []byte(`{"callsign":"Colt 1-1"}`), 0o644)
	if a.load(); !a.cfg.Welcomed {
		t.Error("assistant montré à une personne qui a déjà Ogma")
	}
}
