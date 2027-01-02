package voices

// In Shared mode, ATC hears the pilot through SRS, whatever the bridge answers. What went out on a
// frequency of ATC is therefore never left to the other program, not even the words of one of its commands.

// shared decides who a message is for in Shared mode; exact: the other program has a command for these very
// words. When Ogma cannot know whether ATC hears it, nobody else gets it: a message can be said again, a
// command given twice cannot be taken back (lock held).
func (b *Bridge) shared(text string, h *bridgePress, exact bool) Verdict {
	v := Verdict{V: BridgeVersion, Taken: true, By: "srs"}
	l, ok := b.Voices.Sharing.HostSpoke(h.since)
	if !ok {
		l, ok = h.tuned, h.check
	}
	if !ok {
		v.Why = "impossible de savoir si SRS a transmis ce message. Vérifie tes touches radio dans SRS"
		return v
	}
	if len(l) > 0 {
		b.Voices.Field.Remap(l)
	}
	switch {
	case len(b.E.Listeners(l)) > 0:
		v.Heard = true
	case b.E.Concerns(b.Own(), text, append([]float64{}, l...), exact) == "":
		v.Taken, v.By = false, "none"
	case len(l) == 0:
		v.Why = "SRS n'a pas transmis ce message à l'ATC"
	default:
		v.Why = b.E.Deaf(l)
	}
	return v
}
