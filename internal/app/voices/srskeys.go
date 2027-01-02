package voices

import "time"

// keyed notes what the SRS keys do, and returns the radio they transmit on, 0 if none. The key that only
// transmits uses the last radio selected, as in SRS (lock held).
func (a *Voices) keyed(radio int, on bool) int {
	if radio > 0 {
		a.selected = radio
	}
	if !on {
		return 0
	}
	if radio <= 0 {
		radio = max(a.selected, 1)
	}
	a.sent, a.sentAt = radio, time.Now()
	return radio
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
	if r := a.Sets[radio-1]; !r.None && r.On && r.MHz > 1 {
		l = []float64{r.MHz}
	}
	return l, true
}
