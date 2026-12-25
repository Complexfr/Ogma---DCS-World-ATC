package main

import "testing"

// Chaque phrase du calibrage, bien dite, est comprise.
func TestCalibPhrases(t *testing.T) {
	for _, p := range calibPhrases {
		if s := p.shown("Batumi", "Colt 1-1"); !p.check(s, "Colt 1-1", batumi) {
			e := newEngine(batumi)
			x := e.Pilot("own", "Colt 1-1")
			x.Phase = p.phase
			t.Errorf("%q attendu %s : %+v", s, p.intent, parse(s, "Colt 1-1", e.prior(x), batumi))
		}
	}
}
