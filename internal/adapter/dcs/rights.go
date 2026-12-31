package dcs

import (
	"time"
)

type Rights struct{ Own, Obj, Mp, Host right }

func (r *Rights) Set(m ExportMsg, now time.Time) {
	r.Own.set(m.Own, now)
	r.Obj.set(m.Obj, now)
	r.Mp.set(m.MP, now)
	r.Host.set(m.Host, now)
}

func (r *Rights) OwnOK(now time.Time) (ok, known bool) { return r.Own.Get(now) }
