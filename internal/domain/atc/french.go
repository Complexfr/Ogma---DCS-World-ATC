package atc

import (
	"ogma/internal/domain/french"
)

// speaksFrench tells whether a position speaks French.
func (e *Engine) speaksFrench(svc string) bool { return e.French }

// InFrench translates a message when the position speaks French.
func (e *Engine) InFrench(svc, text, callsign string) string {
	if !e.speaksFrench(svc) {
		return text
	}
	return french.ToFrench(text, callsign, nil)
}

// English turns what the pilot says back into English.
func (e *Engine) English(text string) string {
	e.said = ""
	if !e.French {
		return text
	}
	e.said = text
	return french.FromFrench(text)
}

// Shown is the displayed name of a position.
func (e *Engine) Shown(p *Pilot, svc string) string {
	if e.speaksFrench(svc) {
		return french.FrWordsOf(e.Station(p, svc))
	}
	return e.Station(p, svc)
}
