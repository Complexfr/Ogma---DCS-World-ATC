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

// get: second value true if the value is recent.
func (f right) Get(now time.Time) (v, known bool) {
	return f.v, !f.at.IsZero() && now.Sub(f.at) < 10*time.Second
}

type Rights struct{ Own, Obj, Mp, Host right }

func (r *Rights) Set(m ExportMsg, now time.Time) {
	r.Own.set(m.Own, now)
	r.Obj.set(m.Obj, now)
	r.Mp.set(m.MP, now)
	r.Host.set(m.Host, now)
}

func (r *Rights) OwnOK(now time.Time) (ok, known bool) { return r.Own.Get(now) }
