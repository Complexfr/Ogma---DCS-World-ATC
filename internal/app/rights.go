package app

import (
	"time"
)

// rightsView describes the window's indicator (lock held). Nothing in single
// player when everything is allowed, nor without recent data.
func (a *App) rightsView(now time.Time) map[string]any {
	own, k1 := a.rights.Own.Get(now)
	obj, k2 := a.rights.Obj.Get(now)
	if a.cfg.Source != "dcs" || !k1 || !k2 {
		return nil
	}
	mp, known := a.rights.Mp.Get(now)
	host, _ := a.rights.Host.Get(now)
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
