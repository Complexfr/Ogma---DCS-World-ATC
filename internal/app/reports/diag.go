// Package reports prepares the reports the player may send, without anything personal.
package reports

import (
	"time"

	"ogma/internal/config"
)

const (
	diagOK   = "ok"
	diagWarn = "attention"
	diagBad  = "panne"
	diagIdle = "attente"
)

type finding struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	State string `json:"state"`
	Text  string `json:"text"`
	Raw   string `json:"raw,omitempty"` // phrase heard, never translated
	Fix   string `json:"fix,omitempty"`
	Go    string `json:"go,omitempty"` // page or command that fixes the problem
}

type diagnosis struct {
	State string    `json:"state"`
	Main  string    `json:"main"` // most likely cause, empty otherwise
	List  []finding `json:"list"`
	Trial string    `json:"trial"` // step of the assistant's radio check
}

// Diagnose goes through every step (lock held).
func (a *Reports) Diagnose(now time.Time) diagnosis {
	t := a.Last
	c := &checkup{a: a, t: t, now: now, fresh: !t.Press.IsZero() && now.Sub(t.Press) < config.Reports.PressFresh, srs: !a.Alone(), d: diagnosis{State: diagOK, List: []finding{}}}
	c.voices()
	c.microphone()
	if !c.srs {
		c.talkKey()
	}
	if a.Cfg.Source == "dcs" {
		c.dcs()
	}
	if a.Standby() {
		c.add("autre", "Contrôle", diagWarn, "Un autre Ogma contrôle déjà.", "Parle-lui sur sa fréquence : le tien reste muet et prend le relais s'il se coupe.", "")
	}
	c.frequency()
	c.phrase()
	c.sound()
	c.mainCause()
	c.d.Trial = c.trial()
	return c.d
}
