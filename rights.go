package main

import "time"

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
func (f right) get(now time.Time) (v, known bool) {
	return f.v, !f.at.IsZero() && now.Sub(f.at) < 10*time.Second
}

type rights struct{ own, obj, mp, host right }

func (r *rights) set(m exportMsg, now time.Time) {
	r.own.set(m.Own, now)
	r.obj.set(m.Obj, now)
	r.mp.set(m.MP, now)
	r.host.set(m.Host, now)
}

func (r *rights) ownOK(now time.Time) (ok, known bool) { return r.own.get(now) }

// rightsView describes the window's indicator (lock held). Nothing in single
// player when everything is allowed, nor without recent data.
func (a *App) rightsView(now time.Time) map[string]any {
	own, k1 := a.rights.own.get(now)
	obj, k2 := a.rights.obj.get(now)
	if a.cfg.Source != "dcs" || !k1 || !k2 {
		return nil
	}
	mp, known := a.rights.mp.get(now)
	host, _ := a.rights.host.get(now)
	who := "Ce serveur"
	switch {
	case !known:
		if own && obj {
			who = "Cette partie"
		}
	case !mp && own && obj:
		return nil
	case !mp:
		who = "Ta partie solo"
	case host:
		who = "Ton serveur"
	}
	note := "Tout est permis : Ogma te suit et te sépare des autres avions."
	switch {
	case !own && !obj:
		note = "Ogma ne te voit pas et répond d'après ce que tu annonces, comme si tu étais seul."
	case !own:
		note = "Ogma ne te voit pas et répond d'après ce que tu annonces."
	case !obj:
		note = "Ogma te guide comme si tu étais seul, sans information de trafic."
	}
	if !own && a.e.Tr.Own != nil && now.Sub(a.lastTac) < 5*time.Second || !obj && now.Sub(a.lastTac) < 5*time.Second {
		note = "Tacview fournit les positions que le serveur n'exporte pas."
	}
	return map[string]any{"who": who, "own": own, "obj": obj, "note": note}
}
