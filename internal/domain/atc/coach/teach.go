// Package coach tells a beginner what to say next.
package coach

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"

	"ogma/internal/domain/atc/carrier"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/french"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
)

// Coach finds the next phrase to say.
type Coach struct {
	*desk.Desk
}

var reIdle = regexp.MustCompile(`^report (?:ready|runway vacated|leaving|when|established)`)

// Hint suggests the next phrase, in the position's language.
func (e *Coach) Hint(p *model.Pilot) model.Hint {
	if h, ok := e.sideHint(); ok {
		return h // in English
	}
	h := e.fieldHint(p)
	if e.French {
		h.Say, h.Why = french.FrSay(h.Say, p.Callsign), french.FrTips.Replace(h.Why)
	}
	return h
}

func (e *Coach) fieldHint(p *model.Pilot) model.Hint {
	cs, now := p.Callsign, e.Now()
	call := func(svc, s string) string {
		if p.Svc == "" && !p.Greeted || p.Svc != "" && (p.Svc != svc || !p.Greeted) || p.Sent == svc {
			return e.Station(p, svc) + ", " + cs + ", " + s
		}
		return cs + ", " + s
	}
	if p.Confirm != nil && now.Sub(p.LastAt) < 40*time.Second {
		return model.Hint{Say: "Affirm, " + cs, Why: "Il demande une confirmation. Sinon : « negative », puis ta demande."}
	}
	if p.IFR.Talk && p.IFR.App == model.AppRadar {
		return model.Hint{Say: "", Why: "Approche radar : suis les caps sans répondre."}
	}
	if p.Due(now) {
		s := model.ReadbackText(p.Last)
		return model.Hint{Say: strings.ToUpper(s[:1]) + s[1:] + ", " + cs, Why: "Répète la consigne."}
	}
	if p.Sent != "" && p.Sent != p.Svc && now.Sub(p.Told["handoff"]) < 10*time.Minute {
		s := "with you"
		if p.Sent == station.Tower && p.Phase == model.PhHold || p.Sent == station.Tower && p.Phase == model.PhTaxi {
			s = strings.TrimPrefix(e.ReadyCall(p), "report ")
		} else if p.Sent == station.Ground {
			s = "runway vacated"
		}
		f := e.F.FreqText(station.Tower)
		if station.EnRoute(p.Sent) {
			f = station.Mhz(e.Zone(p).Freqs(p.Sent)[:1])
		} else {
			f = e.F.FreqText(p.Sent)
		}
		return model.Hint{Say: e.Station(p, p.Sent) + ", " + cs + ", " + s, Why: "Passe sur " + e.Dial(e.Station(p, p.Sent), f) + ", puis appelle."}
	}
	o := e.Track(p)
	if o == nil {
		return model.Hint{Say: "", Why: "Position inconnue : fais ta demande quand tu veux."}
	}
	v := o.Pos.Sub(e.F.Center())
	arr, _ := e.Runways()
	if p.Rwy != "" {
		arr = p.Rwy
	}
	switch p.Phase {
	case model.PhNew, model.PhLeft:
		if o.Ground {
			if p.Phase == model.PhLeft {
				return model.Hint{}
			}
			return model.Hint{Say: call(station.Ground, "request start-up"), Why: "Demande la mise en route."}
		}
		svc := station.Tower
		if v.Len() > 20*geo.Nm {
			svc = station.Approach
		}
		if v.Len() > 60*geo.Nm || p.Phase == model.PhLeft && v.Len() > 25*geo.Nm {
			return model.Hint{Say: "", Why: "En route. Appelle l'approche vers 40 milles du terrain."}
		}
		return model.Hint{Say: call(svc, fmt.Sprintf("%s %s, inbound for landing", phrase.Miles(v.Len()), phrase.Cardinal(v.Hdg()))), Why: "Annonce ta position et ta demande."}
	case model.PhStart:
		return model.Hint{Say: call(station.Ground, "request taxi"), Why: "Moteurs en route, prêt à rouler."}
	case model.PhTaxi, model.PhHold:
		if p.Pending == "takeoff" {
			return model.Hint{Say: "", Why: "Attends l'autorisation de la tour."}
		}
		if o.Pos.Sub(e.HoldPos(p, e.Dep(p))).Len() > 150 && p.Phase == model.PhTaxi {
			return model.Hint{Say: "", Why: "Roule jusqu'au point d'arrêt de la piste " + e.Dep(p) + "."}
		}
		return model.Hint{Say: call(station.Tower, strings.TrimPrefix(e.ReadyCall(p), "report ")), Why: "Au point d'arrêt, avant d'entrer sur la piste."}
	case model.PhLineup:
		if e.Aligned(p) {
			return model.Hint{Say: call(station.Tower, "ready for departure"), Why: "Aligné et prêt à décoller."}
		}
		return model.Hint{Say: "", Why: "Aligne-toi et attends l'autorisation de décoller."}
	case model.PhTakeoff:
		if o.Ground {
			return model.Hint{Say: "", Why: "Décolle."}
		}
		return model.Hint{Say: call(station.Tower, "airborne"), Why: "Annonce le décollage."}
	case model.PhDep:
		if p.IFR.On {
			return model.Hint{Say: "", Why: "Vol aux instruments : suis la route, le contrôle t'appellera."}
		}
		return model.Hint{Say: cs + ", leaving your frequency", Why: "Quand tu quittes la zone du terrain."}
	case model.PhInbound:
		if pt := e.F.Point(p.Via); pt != nil {
			return model.Hint{Say: call(station.Tower, "point "+pt.Name), Why: "À dire en passant " + pt.Name + "."}
		}
		if p.Overhead {
			return model.Hint{Say: call(station.Tower, "initial runway "+arr), Why: "À 5 milles, dans l'axe de la piste."}
		}
		if p.Vector || p.IFR.App != "" {
			return model.Hint{Say: "", Why: "Suis les caps donnés."}
		}
		if h, ok := reportHint(p.Last, func(s string) string { return call(station.Tower, s) }, arr); ok {
			return h
		}
		return model.Hint{Say: call(station.Tower, fmt.Sprintf("%s %s, runway %s", phrase.Miles(v.Len()), phrase.Cardinal(v.Hdg()), arr)), Why: "Annonce ta position."}
	case model.PhPattern:
		if p.IFR.App != "" && !p.IFR.Fix {
			return model.Hint{Say: call(station.Approach, "established runway "+arr), Why: "Une fois dans l'axe."}
		}
		if p.Pending == "landing" {
			return model.Hint{Say: "", Why: "Continue l'approche et attends l'autorisation."}
		}
		if h, ok := reportHint(p.Last, func(s string) string { return call(station.Tower, s) }, arr); ok {
			return h
		}
		leg, d := o.Leg(e.F, arr)
		switch {
		case leg == "final" && d < 6*geo.Nm:
			return model.Hint{Say: call(station.Tower, fmt.Sprintf("%s final runway %s", phrase.Miles(d), arr)), Why: "Annonce la finale."}
		case leg == "base":
			return model.Hint{Say: call(station.Tower, "base, gear down"), Why: "Annonce l'étape de base."}
		case leg == "downwind" || p.Circuits:
			return model.Hint{Say: call(station.Tower, "downwind runway "+arr), Why: "Travers de la tour, en vent arrière."}
		}
		return model.Hint{Say: call(station.Tower, "final runway "+arr), Why: "Quand tu es en finale."}
	case model.PhCleared:
		return model.Hint{Say: "", Why: "Tu es autorisé. Si l'approche est mauvaise : « " + cs + ", going around »."}
	case model.PhRollout:
		if o.OnRunway(e.F) {
			return model.Hint{Say: "", Why: "Dégage la piste par la prochaine sortie."}
		}
		return model.Hint{Say: call(station.Ground, "runway vacated"), Why: "Quand la piste est dégagée."}
	}
	return model.Hint{}
}

var reReport = regexp.MustCompile(`report (downwind|base|final|\d+ mile final|5 mile initial|initial|10 miles|high key|low key|established)`)

// reportHint repeats the report requested by ATC.
func reportHint(last string, call func(string) string, rwy string) (model.Hint, bool) {
	m := reReport.FindStringSubmatch(last)
	if m == nil {
		return model.Hint{}, false
	}
	s := m[1]
	why := map[string]string{
		"downwind": "En vent arrière, par le travers de la piste.", "base": "En étape de base.", "10 miles": "À 10 milles du terrain.",
		"high key": "À la verticale de la piste.", "low key": "Par le travers du seuil.",
		"established": "Une fois dans l'axe.",
	}[s]
	switch {
	case strings.HasSuffix(s, "initial"):
		why = "Dans l'axe de la piste, avant le break."
	case strings.HasSuffix(s, "mile final"):
		why = "En finale, à " + strings.TrimSuffix(s, " mile final") + " milles du seuil."
	case s == "final":
		why = "En finale."
	case s == "base":
		s = "base, gear down"
	}
	if s != "base, gear down" && s != "10 miles" {
		s += " runway " + rwy
	}
	return model.Hint{Say: call(s), Why: why}, true
}

// sideHint prompts what comes next with the carrier or the AWACS.
func (e *Coach) sideHint() (model.Hint, bool) {
	p := e.Side[station.Boat]
	ship, o := e.Ship(), e.Tr.Own
	if ship == nil || o == nil {
		return model.Hint{}, false
	}
	ph, cs := e.CV.Phase, e.Pilots["own"].Callsign
	if p == nil || ph == "" || ph == carrier.CvLaunch || ph == carrier.CvDeck {
		d := o.Pos.Sub(ship.Pos).Len()
		if d < 300 && math.Abs(o.GS-ship.GS) < 25 && ph != carrier.CvDeck {
			if ph == carrier.CvLaunch {
				return model.Hint{Say: cs + ", airborne", Why: "Après le catapultage."}, true
			}
			return model.Hint{Say: "Carrier Tower, " + cs + ", request launch", Why: "Demande le catapultage."}, true
		}
		// At sea, far from any airfield: we return to the boat.
		if own := e.Pilots["own"]; own.Contacted || o.Ground || d > 60*geo.Nm || o.Pos.Sub(e.F.Center()).Len() < d {
			return model.Hint{}, false
		}
		return model.Hint{Say: fmt.Sprintf("Marshal, %s, %s, inbound for recovery", cs, phrase.Miles(d)), Why: "Premier appel au porte-avions."}, true
	}
	if e.Now().Sub(p.LastAt) < 45*time.Second && !p.LastAt.Before(p.TalkAt) && strings.Contains(p.Last, "contact ") {
		return model.Hint{Say: model.ReadbackText(p.Last) + ", " + cs, Why: "Répète, puis change de fréquence."}, true
	}
	switch ph {
	case carrier.CvHold:
		return model.Hint{Say: "Carrier Tower, " + cs + ", see you at 10", Why: "Quand tu vois le bateau, à 10 milles."}, true
	case carrier.CvCharlie:
		if d, _ := carrier.Astern(ship, o.Pos, carrier.ShipHdg(ship)); d > geo.Nm {
			return model.Hint{Say: cs + ", initial", Why: "À 3 milles derrière le bateau, 800 pieds."}, true
		}
		return model.Hint{Say: cs + ", abeam, gear down", Why: "Par le travers du pont, en vent arrière."}, true
	case carrier.CvMarshal:
		if e.Now().Before(e.CV.Push.Add(-time.Minute)) {
			return model.Hint{Say: cs + fmt.Sprintf(", established angels %d", e.CV.Angels), Why: "Une fois dans l'attente."}, true
		}
		return model.Hint{Say: cs + ", commencing", Why: "À l'heure d'approche donnée."}, true
	case carrier.CvApproach:
		if o.AltFt > 4500 {
			return model.Hint{Say: cs + ", platform", Why: "En passant 5000 pieds."}, true
		}
		return model.Hint{Say: "", Why: "Suis les caps et l'altitude. Appelle la balle à trois quarts de mille."}, true
	case carrier.CvBall:
		return model.Hint{Say: "", Why: "Garde la balle au centre jusqu'au pont."}, true
	}
	return model.Hint{}, true
}

var FaultNames = map[string]string{
	"incompris": "Message non compris", "indicatif": "Indicatif oublié", "station": "Station non nommée au premier appel",
	"collationnement": "Collationnement incomplet", "mots": "Mots non standard", "long": "Message trop long",
}
