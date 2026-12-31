package phrase

// Personalities: each controller has their own, always the same at the same
// position. It changes speaking rate and politeness, never the instructions.
type Persona struct {
	Speed  float32
	Hello  string // added on first contact
	Strict bool   // corrects phraseology slips
}

var Personas = []Persona{
	{1, "", false},
	{0.92, "good day, ", false},
	{1.1, "", false},
	{1.04, "", true},
	{0.96, "welcome, ", false},
}
