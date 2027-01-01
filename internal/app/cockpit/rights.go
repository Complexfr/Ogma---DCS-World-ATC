package cockpit

import (
	"time"

	"ogma/internal/app/core"
	"ogma/internal/config"
)

// Rights tells what the server lets Ogma see.
type Rights struct {
	*core.Base
}

// DcsState summarises the link: indicator colour, state and explanation.
func (a *Rights) DcsState() (color, text, help string) {
	switch {
	case a.DcsLive && a.OwnDenied:
		if ok, known := a.Export.OwnOK(time.Now()); known && !ok {
			return "orange", "DCS connecté, position bloquée", ""
		} else if known {
			return "orange", "DCS connecté, pas encore dans un avion", "Choisis un appareil : Ogma te suivra dès que tu seras aux commandes."
		}
		return "orange", "DCS connecté, sans ta position", "Tu n'es pas encore dans un avion, ou le serveur bloque l'export de ta position."
	case a.DcsLive:
		return "vert", "DCS connecté", ""
	case a.Paused:
		return "orange", "DCS en pause", "La liaison reprend dès que la mission tourne."
	case a.TacLive && a.Hooked:
		return "vert", "DCS connecté par Tacview", "Relance la mission pour activer la liaison, qui donne aussi le vent et la pression."
	case a.TacLive:
		return "vert", "DCS connecté par Tacview", "Installe la liaison pour avoir aussi le vent et la pression, puis relance la mission."
	case !a.Hooked:
		return "rouge", "DCS non connecté", "La liaison n'est pas installée. Installe-la, puis relance la mission."
	case a.DcsRunning:
		return "orange", "DCS lancé, non connecté", "Ogma se connectera dès que tu seras en mission. Si tu y es déjà, enlève la pause, ou relance la mission si tu viens d'installer la liaison."
	}
	return "rouge", "DCS non lancé", "Ogma se connectera tout seul dès que tu seras en mission."
}

// RightsView describes the window's indicator (lock held). Nothing in single
// player when everything is allowed, nor without recent data.
func (a *Rights) RightsView(now time.Time) map[string]any {
	own, k1 := a.Export.Own.Get(now)
	obj, k2 := a.Export.Obj.Get(now)
	if a.Cfg.Source != "dcs" || !k1 || !k2 {
		return nil
	}
	mp, known := a.Export.Mp.Get(now)
	host, _ := a.Export.Host.Get(now)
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
	if !own && a.E.Tr.Own != nil && now.Sub(a.LastTac) < config.Dcs.Live || !obj && now.Sub(a.LastTac) < config.Dcs.Live {
		note = "Tacview fournit les positions que le serveur n'exporte pas."
	}
	return map[string]any{"who": who, "own": own, "obj": obj, "note": note}
}
