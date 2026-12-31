package atc

import (
	"ogma/internal/domain/phrase"
)

func (e *Engine) Persona(p *Pilot) phrase.Persona {
	if !e.Moods || p == nil {
		return phrase.Personas[0]
	}
	return phrase.Personas[(e.SeatVoice(p)/5)%len(phrase.Personas)]
}
