package desk

// Desk is all that the positions share. Each one embeds it.
type Desk struct {
	*State
	*Picture
	*Freqs
	*Radio
	*Met
	*Closures
	*Recording
	*Spacing
	*Airspace
}

// NewDesk sets the positions up around s.
func NewDesk(s *State) *Desk {
	d := &Desk{State: s}
	d.Picture = &Picture{State: s}
	d.Freqs = &Freqs{State: s}
	d.Radio = &Radio{State: s, Picture: d.Picture, Freqs: d.Freqs}
	d.Met = &Met{State: s, Radio: d.Radio}
	d.Closures = &Closures{State: s}
	d.Recording = &Recording{State: s, Radio: d.Radio, Met: d.Met, Closures: d.Closures}
	d.Spacing = &Spacing{State: s, Radio: d.Radio}
	d.Airspace = &Airspace{State: s, Radio: d.Radio}
	return d
}
