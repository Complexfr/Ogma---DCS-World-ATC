package dcs

import (
	"time"
)

// What the server allows to be exported. DCS says so itself: the functions
// LoIsOwnshipExportAllowed and LoIsObjectExportAllowed return the server's
// settings, even on a client.

type right struct {
	v  bool
	at time.Time
}

func (f *right) set(v *bool, now time.Time) {
	if v != nil {
		*f = right{*v, now}
	}
}

// Get: second value true if the value is recent.
func (f right) Get(now time.Time) (v, known bool) {
	return f.v, !f.at.IsZero() && now.Sub(f.at) < 10*time.Second
}
