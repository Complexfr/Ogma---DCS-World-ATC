package voices

import (
	"slices"
	"time"

	"ogma/internal/adapter/srs"
	"ogma/internal/config"
)

// radioLog remembers what the radios were: a message is transcribed seconds after it was said, and the pilot may
// have turned a radio since (docs/adr/0014).
type radioLog struct{ l []radioState }

// radioState is what the radios were from a moment on.
type radioState struct {
	from  time.Time
	key   int                // radio of the SRS key held, 0 if none
	tuned []float64          // all the frequencies the pilot may transmit on
	check bool               // they are known, and matter
	sets  []srs.CockpitRadio // nil if the cockpit is not read
}

// note adds the state of the radios, if it has changed.
func (r *radioLog) note(s radioState) {
	if n := len(r.l); n > 0 {
		x := r.l[n-1]
		if x.key == s.key && x.check == s.check && slices.Equal(x.tuned, s.tuned) && slices.Equal(x.sets, s.sets) {
			return
		}
	}
	old := 0
	for old+1 < len(r.l) && s.from.Sub(r.l[old+1].from) > config.Bridge.Slow+config.Bridge.PressMax {
		old++
	}
	r.l = append(r.l[old:], s)
}

// at gives the state of the radios then, or the oldest one known.
func (r *radioLog) at(t time.Time) (s radioState) {
	for i, x := range r.l {
		if i > 0 && x.from.After(t) {
			break
		}
		s = x
	}
	return s
}
