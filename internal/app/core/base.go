// Package core holds what every part of the program shares: the settings, the engine, the messages shown and the voice.
package core

// Base gathers the parts that all the others use.
type Base struct {
	*State
	*Language
	*Subtitles
	*Cabin
	*Radios
}

// NewBase builds the shared parts around s.
func NewBase(s *State) *Base {
	s.Life = newLife()
	d := &Base{State: s}
	d.Language = &Language{State: s}
	d.Subtitles = &Subtitles{State: s, Language: d.Language}
	d.Cabin = &Cabin{State: s, Subtitles: d.Subtitles}
	d.Radios = &Radios{State: s}
	return d
}
