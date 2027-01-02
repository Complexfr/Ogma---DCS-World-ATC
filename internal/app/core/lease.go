package core

import (
	"time"

	"ogma/internal/config"
)

// Lease is the time during which another program owns the voice of the player (docs/adr/0014): who records a
// sentence is decided when it begins, and looked up here ever after.
type Lease struct{ runs []leased }

type leased struct{ from, to time.Time }

// Renew goes on with the lease, or starts another one: the other program has owned the voice since then.
func (l *Lease) Renew(since, now time.Time) {
	end := now.Add(config.Bridge.Lease)
	if n := len(l.runs); n > 0 && !since.After(l.runs[n-1].to) {
		l.runs[n-1].to = end
		return
	}
	l.runs = append(l.runs[max(0, len(l.runs)-config.Bridge.Kept+1):], leased{since, end})
}

// At tells whether the lease ran then.
func (l *Lease) At(t time.Time) bool {
	for _, r := range l.runs {
		if !t.Before(r.from) && t.Before(r.to) {
			return true
		}
	}
	return false
}

// End is when the lease ends if nothing is heard from the other program.
func (l *Lease) End() (t time.Time) {
	if n := len(l.runs); n > 0 {
		t = l.runs[n-1].to
	}
	return
}
