package main

// Caractères : chaque contrôleur a le sien, toujours le même au même poste.
// Il change le débit et la politesse, jamais les consignes.
type persona struct {
	Speed  float32
	Hello  string // ajouté au premier contact
	Strict bool   // reprend les écarts de phraséologie
}

var personas = []persona{
	{1, "", false},
	{0.92, "good day, ", false},
	{1.1, "", false},
	{1.04, "", true},
	{0.96, "welcome, ", false},
}

func (e *Engine) persona(p *Pilot) persona {
	if !e.Moods || p == nil {
		return personas[0]
	}
	return personas[(e.seatVoice(p)/5)%len(personas)]
}
