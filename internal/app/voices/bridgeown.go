package voices

import (
	"slices"
	"time"

	"ogma/internal/config"
)

// lent tells whether another program listens to the pilot (lock held).
func (a *Voices) lent() bool { return a.Cfg.Bridge && time.Now().Before(a.Lent) }

// opens notes a message that Ogma starts to record (lock held).
func (a *Voices) opens(now time.Time) *recording {
	a.own = slices.DeleteFunc(a.own, func(r *recording) bool { return !r.to.IsZero() && now.Sub(r.to) > config.Bridge.Slow })
	r := &recording{from: now}
	a.own = append(a.own, r)
	return r
}

// drop forgets a message in which nothing was heard: it is not for ATC (lock held).
func (a *Voices) drop(r *recording) {
	a.own = slices.DeleteFunc(a.own, func(x *recording) bool { return x == r })
}

// records gives the message that Ogma records now, nil if there is none (lock held).
func (a *Voices) records() *recording {
	for _, r := range a.own {
		if r.to.IsZero() {
			return r
		}
	}
	return nil
}

// ours tells whether Ogma has recorded itself a message of the other program. unsure: nothing tells whether it
// is this one or another. The messages come in order: a recording is for one of them only (lock held).
func (a *Voices) ours(h *bridgePress, text string) (ours, unsure bool) {
	for i, r := range a.own {
		if r == h.rec || r.holds(h, text) {
			a.own = slices.Delete(a.own, 0, i+1)
			return true, false
		}
		unsure = unsure || !h.told && h.sent == nil
	}
	a.own = slices.DeleteFunc(a.own, func(r *recording) bool { return unsure || r.from.Before(h.at) })
	return false, unsure
}
