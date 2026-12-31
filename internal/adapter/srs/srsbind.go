package srs

// srsBind ties a key to a radio of the aircraft. Radio 0: transmit on the last
// selected radio.
type srsBind struct {
	Radio int
	Main  srsBtn
	Mod   *srsBtn
}

func (b srsBind) Label() string {
	if b.Mod != nil {
		return b.Mod.label() + " + " + b.Main.label()
	}
	return b.Main.label()
}
