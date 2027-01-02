package voices

import (
	"slices"
	"time"

	"ogma/internal/adapter/srs"
	"ogma/internal/config"
)

// In Shared mode, ATC hears the pilot through SRS, whatever the bridge answers. What went out on a
// frequency of ATC is therefore never left to the other program, not even the words of one of its commands.

// shared decides who a message is for in Shared mode; exact: the other program has a command for these very
// words. When Ogma cannot know whether ATC hears it, nobody else gets it (lock held).
func (b *Bridge) shared(text string, h *bridgePress, exact bool) Verdict {
	v := Verdict{V: BridgeVersion, Taken: true, By: "srs"}
	l, sure := h.tuned, h.check
	if said, seen := b.within(h); seen {
		b.count(h)
		if len(said) == 0 && h.sent != nil && h.check && len(b.E.Listeners(h.tuned)) > 0 { // late, or lost on the way
			v.Why = "SRS n'a pas transmis ce message à l'ATC"
			return v
		}
		l, sure = airwaves(said), true
	}
	if !sure {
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

// within lists what the server heard from the player while message h was said, and not tied to another one.
// seen is false if this Ogma does not know what the server hears (lock held).
func (b *Bridge) within(h *bridgePress) (l []srs.Spoken, seen bool) {
	l, seen = b.Voices.Sharing.HostSpoke()
	to := b.next(h)
	if h.sent != nil && !h.sent.to.IsZero() {
		to = h.sent.to.Add(config.Srs.VoiceEnd)
	}
	return slices.DeleteFunc(l, func(x srs.Spoken) bool {
		tied := slices.ContainsFunc(b.counted, func(t time.Time) bool { return t.Equal(x.From) || !h.told && t.After(x.From) })
		return tied || !x.To.After(h.since) || !x.From.Before(to)
	}), seen
}

// count ties to message h what the server heard of it: the next message does not take it for its own. What is
// still being said may be the next message already, unless the key of this one is known (lock held).
func (b *Bridge) count(h *bridgePress) {
	old := time.Now().Add(-2 * config.Bridge.Slow)
	b.counted = slices.DeleteFunc(b.counted, func(t time.Time) bool { return t.Before(old) })
	l, _ := b.within(h)
	for _, x := range l {
		if x.Over || h.sent != nil {
			b.counted = append(b.counted, x.From)
		}
	}
}

// airwaves lists the frequencies of voice messages, in MHz.
func airwaves(said []srs.Spoken) (l []float64) {
	for _, x := range said {
		for _, t := range x.On {
			if t.Mod <= 1 {
				l = append(l, t.MHz())
			}
		}
	}
	return l
}
