// Package coach tells a beginner what to say next.
package coach

import (
	"fmt"
	"math"
	"regexp"
	"strings"

	"ogma/internal/config"
	"ogma/internal/domain/atc/carrier"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/french"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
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

// fieldHint prompts what comes next with the airfield.
func (e *Coach) fieldHint(p *model.Pilot) model.Hint {
	if h, ok := e.replyHint(p); ok {
		return h
	}
	o := e.Track(p)
	if o == nil {
		return model.Hint{Say: "", Why: "Position inconnue : fais ta demande quand tu veux."}
	}
	arr, _ := e.Runways()
	if p.Rwy != "" {
		arr = p.Rwy
	}
	if hint := phaseHints[p.Phase]; hint != nil {
		return hint(&situation{Coach: e, p: p, o: o, v: o.Pos.Sub(e.F.Center()), rwy: arr})
	}
	return model.Hint{}
}

// replyHint prompts what ATC's last message calls for: an answer, a readback, a call to
// the next position. False if it calls for nothing.
func (e *Coach) replyHint(p *model.Pilot) (model.Hint, bool) {
	cs, now := p.Callsign, e.Now()
	if p.Confirm != nil && now.Sub(p.LastAt) < config.Talk.Answer {
		return model.Hint{Say: "Affirm, " + cs, Why: "Il demande une confirmation. Sinon : « negative », puis ta demande."}, true
	}
	if p.IFR.Talk && p.IFR.App == model.AppRadar {
		return model.Hint{Say: "", Why: "Approche radar : suis les caps sans répondre."}, true
	}
	if p.Due(now) {
		s := model.ReadbackText(p.Last)
		return model.Hint{Say: strings.ToUpper(s[:1]) + s[1:] + ", " + cs, Why: "Répète la consigne."}, true
	}
	if p.Sent != "" && p.Sent != p.Svc && now.Sub(p.Told["handoff"]) < config.Coach.HandoffLife {
		return e.handoffHint(p), true
	}
	return model.Hint{}, false
}

// handoffHint prompts the first call to the position the pilot was handed off to.
func (e *Coach) handoffHint(p *model.Pilot) model.Hint {
	s := "with you"
	if p.Sent == station.Tower && (p.Phase == model.PhHold || p.Phase == model.PhTaxi) {
		s = strings.TrimPrefix(e.ReadyCall(p), "report ")
	} else if p.Sent == station.Ground {
		s = "runway vacated"
	}
	f := ""
	if station.EnRoute(p.Sent) {
		f = station.Mhz(e.Zone(p).Freqs(p.Sent)[:1])
	} else {
		f = e.F.FreqText(p.Sent)
	}
	return model.Hint{Say: e.Station(p, p.Sent) + ", " + p.Callsign + ", " + s, Why: "Passe sur " + e.Dial(e.Station(p, p.Sent), f) + ", puis appelle."}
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
		return e.boatFirstCall(ship, o)
	}
	if e.Now().Sub(p.LastAt) < config.Talk.Readback && !p.LastAt.Before(p.TalkAt) && strings.Contains(p.Last, "contact ") {
		return model.Hint{Say: model.ReadbackText(p.Last) + ", " + cs, Why: "Répète, puis change de fréquence."}, true
	}
	return e.boatHint(ship, o, cs), true
}

// boatFirstCall prompts the call that starts a launch or a recovery. False: the aircraft
// has nothing to do with the ship.
func (e *Coach) boatFirstCall(ship, o *traffic.Track) (model.Hint, bool) {
	own, ph := e.Pilots["own"], e.CV.Phase
	d := o.Pos.Sub(ship.Pos).Len()
	if d < 300 && math.Abs(o.GS-ship.GS) < 25 && ph != carrier.CvDeck {
		if ph == carrier.CvLaunch {
			return model.Hint{Say: own.Callsign + ", airborne", Why: "Après le catapultage."}, true
		}
		return model.Hint{Say: "Carrier Tower, " + own.Callsign + ", request launch", Why: "Demande le catapultage."}, true
	}
	// At sea, far from any airfield: we return to the boat.
	if own.Contacted || o.Ground || d > config.Coach.BoatWithin || o.Pos.Sub(e.F.Center()).Len() < d {
		return model.Hint{}, false
	}
	return model.Hint{Say: fmt.Sprintf("Marshal, %s, %s, inbound for recovery", own.Callsign, phrase.Miles(d)), Why: "Premier appel au porte-avions."}, true
}

// boatHint prompts the next report of a recovery in progress.
func (e *Coach) boatHint(ship, o *traffic.Track, cs string) model.Hint {
	switch e.CV.Phase {
	case carrier.CvHold:
		return model.Hint{Say: "Carrier Tower, " + cs + ", see you at 10", Why: "Quand tu vois le bateau, à 10 milles."}
	case carrier.CvCharlie:
		if d, _ := carrier.Astern(ship, o.Pos, carrier.ShipHdg(ship)); d > config.Coach.BoatInitial {
			return model.Hint{Say: cs + ", initial", Why: "À 3 milles derrière le bateau, 800 pieds."}
		}
		return model.Hint{Say: cs + ", abeam, gear down", Why: "Par le travers du pont, en vent arrière."}
	case carrier.CvMarshal:
		if e.Now().Before(e.CV.Push.Add(-config.Coach.PushSoon)) {
			return model.Hint{Say: cs + fmt.Sprintf(", established angels %d", e.CV.Angels), Why: "Une fois dans l'attente."}
		}
		return model.Hint{Say: cs + ", commencing", Why: "À l'heure d'approche donnée."}
	case carrier.CvApproach:
		if o.AltFt > 4500 {
			return model.Hint{Say: cs + ", platform", Why: "En passant 5000 pieds."}
		}
		return model.Hint{Say: "", Why: "Suis les caps et l'altitude. Appelle la balle à trois quarts de mille."}
	case carrier.CvBall:
		return model.Hint{Say: "", Why: "Garde la balle au centre jusqu'au pont."}
	}
	return model.Hint{}
}

var FaultNames = map[string]string{
	"incompris": "Message non compris", "indicatif": "Indicatif oublié", "station": "Station non nommée au premier appel",
	"collationnement": "Collationnement incomplet", "mots": "Mots non standard", "long": "Message trop long",
}
