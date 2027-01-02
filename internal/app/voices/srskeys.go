package voices

import (
	"slices"
	"time"

	"ogma/internal/config"
)

// way is where a message goes. It is noted when the key goes down: the pilot may turn the radio while
// speaking, and the cockpit may no longer be read when the message arrives.
type way struct {
	radio int       // number in the aircraft, 0 if unknown
	tuned []float64 // its frequencies
	check bool      // they are known, and matter
	why   string    // why nobody can hear it
}

// sending is a message sent with a radio key of SRS.
type sending struct {
	way
	from, to time.Time // to is zero while the key is held
	taken    bool      // tied to a message of the other program
}

// readKeys reads the SRS keys: the radio they transmit on, 0 if none. One reader at a time, so that an old
// reading is never noted after a newer one.
func (a *Voices) readKeys() (radio int, on bool) {
	a.reading.Lock()
	defer a.reading.Unlock()
	radio, on = a.Keys()
	a.Under(func() { radio = a.keyed(radio, on) })
	return radio, on
}

// keyed notes what the SRS keys do, and returns the radio they transmit on, 0 if none. The key that only
// transmits uses the last radio selected, as in SRS (lock held).
func (a *Voices) keyed(radio int, on bool) int {
	if radio > 0 {
		a.selected = radio
	}
	if !on {
		radio = 0
	} else if radio <= 0 {
		radio = max(a.selected, 1)
	}
	now, held := time.Now(), false
	for _, x := range a.sendings {
		if x.to.IsZero() && x.radio != radio {
			x.to = now
		}
		held = held || x.to.IsZero()
	}
	if on && !held && a.Cfg.Bridge {
		a.sendings = append(a.sendings, &sending{way: a.way(radio), from: now})
	}
	a.sendings = slices.DeleteFunc(a.sendings, func(x *sending) bool { return !x.to.IsZero() && now.Sub(x.to) > config.Bridge.Slow })
	return radio
}

// claim gives the last message sent with an SRS key that fits, for one message of the other program only; nil
// if there is none (lock held).
func (a *Voices) claim(fits func(x *sending) bool) *sending {
	for _, x := range slices.Backward(a.sendings) {
		if !x.taken && fits(x) {
			x.taken = true
			return x
		}
	}
	return nil
}

// way tells where a message sent on a radio goes now (lock held).
func (a *Voices) way(radio int) way {
	w := way{radio: radio}
	if a.Alone() {
		w.tuned, w.check, w.why = a.KeyRadio(radio)
	} else {
		w.tuned, w.check = a.srsRadio(radio)
	}
	return w
}

// srsRadio gives the frequency SRS transmits on; radio is the one of the SRS key held, 0 if there is none.
// ok is false if Ogma cannot tell (lock held).
func (a *Voices) srsRadio(radio int) (l []float64, ok bool) {
	if radio <= 0 {
		return nil, a.SrsProfile().Readable() // no key: nothing goes out
	}
	if !a.Cockpit() || radio > len(a.Sets) {
		return nil, false
	}
	r := a.Sets[radio-1]
	if r.None {
		return nil, r.Dev == 0 // the aircraft has this radio, but does not give its frequency
	}
	if r.On && r.MHz > 1 {
		l = []float64{r.MHz}
	}
	return l, true
}
