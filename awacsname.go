package main

import (
	"strings"
	"time"
)

// Indicatif de l'AWACS : celui de la mission, lu par OgmaHook.lua, sauf si le
// pilote en a écrit un.

func (e *Engine) sideName(svc string) string {
	if svc == svcAwacs && e.Awacs != "" {
		return e.Awacs
	}
	return sideNames[svc]
}

// awacsWord garde un nom prononçable, sans numéro : « overlord 1-1 » devient « Overlord ».
func awacsWord(s string) string {
	s = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
			return r
		}
		return ' '
	}, noAccents(s))
	w := strings.Fields(strings.ToLower(s))
	n := 0
	for i, x := range w {
		if n += len(x) + 1; n > 21 {
			w = w[:i]
			break
		}
		w[i] = strings.ToUpper(x[:1]) + x[1:]
	}
	return strings.Join(w, " ")
}

func (a *App) onAwacs(m exportMsg) {
	if a.cfg.Source != "dcs" {
		return
	}
	a.awacs, a.awacsAt = awacsWord(m.Text), time.Now()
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
