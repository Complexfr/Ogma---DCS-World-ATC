package atc

import "ogma/internal/config"

// Agreed keeps what the pilot has confirmed after a proposal, until Ogma closes, in memory only: the lessons do not
// hold every phrase, and the player may have turned them off. The same words are not asked elsewhere twice.
type Agreed struct{ of map[string]string }

// Find gives the request confirmed for these words, empty if there is none.
func (a *Agreed) Find(norm string) string { return a.of[norm] }

// Keep notes the request confirmed for these words.
func (a *Agreed) Keep(norm, in string) {
	if a.of == nil || len(a.of) >= config.Aid.Agreed {
		a.of = map[string]string{}
	}
	a.of[norm] = in
}

// Forget drops these words: the pilot has said no.
func (a *Agreed) Forget(norm string) { delete(a.of, norm) }
