package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"ogma/internal/adapter/desktop"
	"ogma/internal/app/core"
	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/sim"
)

func diagApp(t *testing.T) *App {
	a := emptyApp()
	a.Dir = t.TempDir()
	a.Cfg = core.Defaults()
	a.E = atc.New(geo.Batumi)
	a.Sim = sim.New(geo.Batumi)
	a.Speech = make(chan core.Speech, 50)
	a.VoiceOK = "prête"
	a.Mic = &desktop.Mic{}
	return a
}

func TestDiagnose(t *testing.T) {
	now := time.Now()
	at := core.Attempt{Press: now.Add(-3 * time.Second)}
	for _, c := range []struct {
		name, main, trial string
		set               func(*App)
	}{
		{"neuf", "", "parle", func(a *App) {}},
		{"voix absentes", "voix", "parle", func(a *App) { a.VoiceOK = "à télécharger" }},
		{"sans micro", "micro", "parle", func(a *App) { a.MicErr = "x" }},
		{"micro muet", "micro", "raté", func(a *App) { a.Last = at; a.Last.Empty, a.Last.Weak = true, true }},
		{"sans touche", "touche", "parle", func(a *App) { a.Cfg.PTT = desktop.PTT{} }},
		{"trop court", "touche", "raté", func(a *App) { a.Last = at; a.Last.Short = true }},
		{"mauvaise fréquence", "frequence", "raté", func(a *App) { a.Last = at; a.Last.Why = "personne n'écoute 118.8" }},
		{"DCS fermé", "dcs", "parle", func(a *App) { a.Cfg.Source = "dcs" }},
		{"incomprise", "phrase", "raté", func(a *App) { a.Last = at; a.Last.Heard, a.Last.Missed = "banana", true }},
		{"répondu", "", "reçu", func(a *App) { a.Last = at; a.Last.Heard, a.Last.Answer = "radio check", now }},
		{"collationnement", "", "attends", func(a *App) { a.Last = at; a.Last.Heard = "roger" }},
		{"volume nul", "son", "parle", func(a *App) { a.Cfg.Volume = 0 }},
		{"vieille panne", "", "raté", func(a *App) { a.Last = core.Attempt{Press: now.Add(-time.Hour), Why: "x"} }},
	} {
		a := diagApp(t)
		c.set(a)
		if d := a.Reports.Diagnose(now); d.Main != c.main || d.Trial != c.trial {
			t.Errorf("%s: %q %q, want %q %q", c.name, d.Main, d.Trial, c.main, c.trial)
		}
	}
}

// The assistant's radio check, from the message to the answer.
func TestDiagnoseTrial(t *testing.T) {
	a := diagApp(t)
	a.E.Out = func(p *model.Pilot, s string) { a.Radio.Emit(p, s) }
	a.Voices.HearVoice("Batumi Ground, Colt 1-1, radio check", "", nil, false, nil)
	if d := a.Reports.Diagnose(time.Now()); d.Trial != "reçu" || d.Main != "" {
		t.Fatalf("%+v", d)
	}
}

func TestWelcomeOnce(t *testing.T) {
	a := diagApp(t)
	a.Settings.Load()
	if a.Cfg.Welcomed {
		t.Error("no assistant on first launch")
	}
	os.WriteFile(filepath.Join(a.Dir, "config.json"), []byte(`{"callsign":"Colt 1-1"}`), 0o644)
	if a.Settings.Load(); !a.Cfg.Welcomed {
		t.Error("assistant shown to someone who already has Ogma")
	}
}
