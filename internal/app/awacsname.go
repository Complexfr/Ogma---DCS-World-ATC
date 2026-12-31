package app

import (
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/domain/atc/desk"
)

func (a *App) onAwacs(m dcs.ExportMsg) {
	if a.cfg.Source != "dcs" {
		return
	}
	a.awacs, a.awacsAt = desk.AwacsWord(m.Text), time.Now()
	a.setAwacs()
}

func (a *App) setAwacs() {
	n := a.cfg.Awacs
	if n == "" && a.cfg.Source == "dcs" {
		n = a.awacs
	}
	if n == a.e.Awacs {
		return
	}
	a.e.Awacs = n
	if a.rec != nil {
		a.rec.Expect(a.e.Words())
	}
}

func (a *App) staleAwacs(now time.Time) {
	if a.awacs != "" && now.Sub(a.awacsAt) > 15*time.Second {
		a.awacs = ""
		a.setAwacs()
	}
}
