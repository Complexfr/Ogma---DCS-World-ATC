package atc

import (
	"slices"
	"strings"

	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
)

// Where the aircraft is, for another program; empty if it is unknown.
const (
	phaseGround = "ground"
	phaseAir    = "air"
)

// unreadable are the intents that another program is not offered: an answer is an act, and a local procedure
// only makes sense with its name, which the rules read.
var unreadable = []string{"affirm", "ack", "hello", "negative", "local"}

// Readable tells what another program needs to read a message for the controllers (docs/adr/0014): where the aircraft
// is, what ATC waits for, and the requests that make sense now. ok is false if the message needs no reading, an
// emergency in clear words, or is for a station without an airfield, which has its own orders.
func (e *Engine) Readable(p *model.Pilot, text string, tuned []float64) (w desk.Wanted, ok bool) {
	defer func(s string) { e.Said = s }(e.Said)
	text = e.English(text)
	l := e.Listeners(tuned)
	sides := len(l) > 0 && !slices.ContainsFunc(l, func(h phrase.Heard) bool { return !station.IsSide(h.Svc) })
	if sides || e.Addressed(text) != "" || nlu.Declares(text) || urgent(nlu.Parse(text, p.Accepted(), e.Prior(p), e.F)) {
		return w, false
	}
	if o := e.Track(p); o != nil {
		if w.Phase = phaseAir; o.Ground {
			w.Phase = phaseGround
		}
	}
	if c := p.Asks(e.Now()); c != nil && (e.Began.IsZero() || p.Answers(*c, e.Began)) {
		w.Asking = c.Intent
	}
	w.Readback = p.Due(e.Now())
	prior := e.Prior(p)
	for in, x := range phrase.Intents {
		if prior[in] >= 0 && e.fits(p, in) && !slices.Contains(unreadable, in) {
			w.Intents = append(w.Intents, desk.Choice{ID: in, Means: phrase.Or(x.Means, x.Ask), Examples: nlu.Examples(in)})
		}
	}
	slices.SortFunc(w.Intents, func(a, b desk.Choice) int { return strings.Compare(a.ID, b.ID) })
	return w, true
}
