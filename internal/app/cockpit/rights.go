package cockpit

import (
	"strings"
	"time"

	"ogma/internal/app/core"
	"ogma/internal/config"
)

// Rights tells what the server lets Ogma see.
type Rights struct {
	*core.Base

	Located func() (names []string, group bool) // players whose Ogma sends us their position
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

// Sight is what ATC sees of the sky on a server.
type Sight struct {
	Level string `json:"level"` // "none", "others" (not the player), "own", "friends" (and the player), "all"
	Brief string `json:"brief"` // what ATC can do, in a few words
	Title string `json:"title"`
	Note  string `json:"note"`
}

// RightsInfo says in the window what the server allows.
type RightsInfo struct {
	Sight
	Who  string `json:"who"`
	Own  bool   `json:"own"`
	Obj  bool   `json:"obj"`
	Pals string `json:"pals"`
}

// Sight tells whom ATC can keep apart (lock held). Empty when DCS has not said what the server
// allows, and when nothing is missing in single player.
func (a *Rights) Sight(now time.Time) (s Sight, v *RightsInfo) {
	own, k1 := a.Export.Own.Get(now)
	obj, k2 := a.Export.Obj.Get(now)
	if a.Cfg.Source != "dcs" || !k1 || !k2 {
		return
	}
	who := a.server(own && obj, now)
	if who == "" {
		return
	}
	tac := now.Sub(a.LastTac) < config.Dcs.Live // Tacview gives what the server does not export
	s = a.sight(own || tac && a.E.Tr.Own != nil, obj || tac)
	if tac && !(own && obj) {
		s.Note = "Tacview fournit les positions que le serveur n'exporte pas."
	}
	return s, &RightsInfo{Sight: s, Who: who, Own: own, Obj: obj, Pals: a.pals()}
}

// pals names the other players whose position Ogma can receive: the friends, or the linked players.
func (a *Rights) pals() string {
	if names, group := a.Located(); len(names) > 0 && !group {
		return "Joueurs reliés"
	}
	return "Tes amis"
}

// server names the game, empty in single player when everything is allowed.
func (a *Rights) server(all bool, now time.Time) string {
	mp, known := a.Export.Mp.Get(now)
	host, _ := a.Export.Host.Get(now)
	switch {
	case !known && all:
		return "Cette partie"
	case !known:
		return "Ce serveur"
	case !mp && all:
		return ""
	case !mp:
		return "Ta partie solo"
	case host:
		return "Ton serveur"
	}
	return "Ce serveur"
}

func (a *Rights) sight(own, obj bool) Sight {
	names, group := a.Located()
	switch {
	case own && obj:
		return Sight{"all", "Séparation totale", "L'ATC voit tous les avions", "Il peut te séparer de tout le trafic."}
	case obj:
		return Sight{"others", "Tu es invisible", "L'ATC voit les autres avions, mais pas toi", "Il répond d'après ce que tu annonces et ne peut pas te séparer d'eux."}
	case !own:
		return Sight{"none", "Aucune position", "L'ATC ne voit aucun avion", "Il répond d'après ce que tu annonces et ne sépare personne. Regarde dehors."}
	case len(names) > 0:
		brief, title := "Séparation entre joueurs reliés", "L'ATC ne voit que toi et les joueurs reliés"
		if group {
			brief, title = "Séparation entre amis", "L'ATC ne voit que toi et tes amis"
		}
		return Sight{"friends", brief, title, "Il vous sépare entre vous : " + strings.Join(names, ", ") + ". D'autres avions peuvent voler sans qu'il les voie."}
	case group:
		return Sight{"own", "Guidage sans séparation", "L'ATC ne voit que toi", "D'autres avions peuvent voler sans qu'il les voie. Aucun ami n'envoie encore sa position."}
	}
	return Sight{"own", "Guidage sans séparation", "L'ATC ne voit que toi", "D'autres avions peuvent voler sans qu'il les voie. En mode Entre amis, il verrait aussi tes amis."}
}
