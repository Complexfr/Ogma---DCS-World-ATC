package voices

import (
	"fmt"
	"slices"
	"time"

	"ogma/internal/config"
	"ogma/internal/domain/atc/model"
)

// readKeys reads the SRS keys, and notes the radios: the one the keys transmit on, 0 if none. One reader at a time,
// so that an old reading is never noted after a newer one.
func (a *Voices) readKeys() (radio int, on bool) {
	a.reading.Lock()
	defer a.reading.Unlock()
	radio, on = a.Keys()
	a.Under(func() {
		if radio > 0 {
			a.selected = radio
		}
		if !on {
			radio = 0
		} else if radio <= 0 {
			radio = max(a.selected, 1) // the key that only transmits uses the last radio selected, as in SRS
		}
		a.radios.note(a.radiosNow(radio))
	})
	return radio, on
}

// radiosNow gives the state of the radios; key is the radio of the SRS key held (lock held).
func (a *Voices) radiosNow(key int) radioState {
	s := radioState{from: time.Now(), key: key}
	if s.tuned, s.check = a.Tuned(); a.Cockpit() {
		s.sets = slices.Clone(a.Sets)
	}
	return s
}

// KeyRadio returns the frequencies of a key. radio is the radio's number, or 0 for
// Ogma's keys, which transmit on all of them. why explains why nobody can hear
// (lock held).
func (a *Voices) KeyRadio(radio int) (l []float64, on bool, why string) {
	return a.reached(a.radiosNow(0), radio)
}

// reached does the same with the radios as they were (lock held).
func (a *Voices) reached(s radioState, radio int) (l []float64, on bool, why string) {
	if !s.check {
		return nil, false, ""
	}
	l = slices.Clone(s.tuned)
	if radio > 0 && s.sets != nil {
		if radio > len(s.sets) {
			return nil, true, fmt.Sprintf("pas de radio %d dans cet avion", radio)
		}
		r := s.sets[radio-1]
		switch {
		case r.None:
			return nil, true, r.Name + " ne joint pas l'ATC"
		case !r.On || r.MHz <= 1:
			return nil, true, r.Name + " est éteinte"
		}
		l = []float64{r.MHz}
	}
	if len(l) == 0 {
		return nil, true, "radio du cockpit éteinte"
	}
	a.Field.Remap(l)
	if len(a.E.Listeners(l)) == 0 {
		why = a.E.Deaf(l)
		if c := &a.E.Push; c.Ch > 0 && a.E.Now().Sub(c.At) < config.Radio.PresetLife {
			why += fmt.Sprintf(" : le canal %d devait donner %s. Reviens sur la fréquence d'avant et dis « wrong preset, say frequency »", c.Ch, model.FreqWords(c.Mhz))
		} else {
			why += a.Field.DeafHelp(l)
		}
	}
	return l, true, why
}
