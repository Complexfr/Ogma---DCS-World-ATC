package atc

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"ogma/internal/domain/french"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
)

// School mode: the next phrase to say, then the grade for what was said.

// reItem picks out what a pilot must read back from an instruction.
var reItem = regexp.MustCompile(`start-up approved|taxi to (?:holding point \w+|parking|\w+)|hold short|hold position|line up and wait|cross runway|` +
	`cleared (?:for takeoff|to land|touch and go|low approach|(?:for the )?option|[\w ]+ approach|to [A-Z][\w-]+(?: [A-Z][\w-]+)*)|go around|` +
	`runway (?:in use )?\d\d[LRC]?|(?:turn (?:left|right) )?(?:fly )?heading \d{3}|(?:climb and maintain|descend and maintain|climb|descend|maintain|altitude) (?:\d+ feet|flight level \d+)|` +
	`squawk (?:\d{4}(?: ident)?|ident)|(?:QNH|QFE|altimeter) [\d.]+|contact .+? on [\d.]+\d|report [\w ]+`)

var reIdle = regexp.MustCompile(`^report (?:ready|runway vacated|leaving|when|established)`)

var rePressItem = regexp.MustCompile(`^(?:QNH|QFE|altimeter) `)

// ReadbackText is the readback expected for an ATC message.
func ReadbackText(last string) string {
	var l []string
	rwy, press := false, false
	for _, x := range reItem.FindAllString(stripAgain(last), -1) {
		if strings.HasPrefix(x, "report ") {
			continue // a "wilco" is enough
		}
		if strings.HasPrefix(x, "contact ") {
			x = strings.TrimPrefix(x, "contact ")
		}
		if rePressItem.MatchString(x) { // a single unit is enough
			if press {
				continue
			}
			press = true
		}
		if strings.HasPrefix(x, "runway ") {
			if rwy {
				continue
			}
			rwy = true
		}
		if !slices.Contains(l, x) {
			l = append(l, x)
		}
	}
	return strings.Join(l, ", ")
}

// Hint is the phrase prompted to the pilot.
type Hint struct {
	Say string `json:"say"` // in English, empty if there is nothing to say
	Why string `json:"why"` // in French
}

// Due is true when the last ATC message expects a readback.
func (p *Pilot) Due(now time.Time) bool {
	return p.LastKind != "" && !p.LastAt.Before(p.TalkAt) && now.Sub(p.LastAt) < 45*time.Second && ReadbackText(p.Last) != ""
}

// Hint suggests the next phrase, in the position's language.
func (e *Engine) Hint(p *Pilot) Hint {
	if h, ok := e.sideHint(); ok {
		return h // in English
	}
	h := e.fieldHint(p)
	if e.French {
		h.Say, h.Why = french.FrSay(h.Say, p.Callsign), french.FrTips.Replace(h.Why)
	}
	return h
}

func (e *Engine) fieldHint(p *Pilot) Hint {
	cs, now := p.Callsign, e.Now()
	call := func(svc, s string) string {
		if p.Svc == "" && !p.Greeted || p.Svc != "" && (p.Svc != svc || !p.Greeted) || p.Sent == svc {
			return e.Station(p, svc) + ", " + cs + ", " + s
		}
		return cs + ", " + s
	}
	if p.Confirm != nil && now.Sub(p.LastAt) < 40*time.Second {
		return Hint{"Affirm, " + cs, "Il demande une confirmation. Sinon : « negative », puis ta demande."}
	}
	if p.IFR.Talk && p.IFR.App == appRadar {
		return Hint{"", "Approche radar : suis les caps sans répondre."}
	}
	if p.Due(now) {
		s := ReadbackText(p.Last)
		return Hint{strings.ToUpper(s[:1]) + s[1:] + ", " + cs, "Répète la consigne."}
	}
	if p.Sent != "" && p.Sent != p.Svc && now.Sub(p.Told["handoff"]) < 10*time.Minute {
		s := "with you"
		if p.Sent == station.Tower && p.Phase == PhHold || p.Sent == station.Tower && p.Phase == PhTaxi {
			s = strings.TrimPrefix(e.readyCall(p), "report ")
		} else if p.Sent == station.Ground {
			s = "runway vacated"
		}
		f := e.F.FreqText(station.Tower)
		if station.EnRoute(p.Sent) {
			f = station.Mhz(e.Zone(p).Freqs(p.Sent)[:1])
		} else {
			f = e.F.FreqText(p.Sent)
		}
		return Hint{e.Station(p, p.Sent) + ", " + cs + ", " + s, "Passe sur " + e.dial(e.Station(p, p.Sent), f) + ", puis appelle."}
	}
	o := e.track(p)
	if o == nil {
		return Hint{"", "Position inconnue : fais ta demande quand tu veux."}
	}
	v := o.Pos.Sub(e.F.Center())
	arr, _ := e.Runways()
	if p.Rwy != "" {
		arr = p.Rwy
	}
	switch p.Phase {
	case PhNew, PhLeft:
		if o.Ground {
			if p.Phase == PhLeft {
				return Hint{}
			}
			return Hint{call(station.Ground, "request start-up"), "Demande la mise en route."}
		}
		svc := station.Tower
		if v.Len() > 20*geo.Nm {
			svc = station.Approach
		}
		if v.Len() > 60*geo.Nm || p.Phase == PhLeft && v.Len() > 25*geo.Nm {
			return Hint{"", "En route. Appelle l'approche vers 40 milles du terrain."}
		}
		return Hint{call(svc, fmt.Sprintf("%s %s, inbound for landing", phrase.Miles(v.Len()), phrase.Cardinal(v.Hdg()))), "Annonce ta position et ta demande."}
	case PhStart:
		return Hint{call(station.Ground, "request taxi"), "Moteurs en route, prêt à rouler."}
	case PhTaxi, PhHold:
		if p.Pending == "takeoff" {
			return Hint{"", "Attends l'autorisation de la tour."}
		}
		if o.Pos.Sub(e.HoldPos(p, p.dep(e))).Len() > 150 && p.Phase == PhTaxi {
			return Hint{"", "Roule jusqu'au point d'arrêt de la piste " + p.dep(e) + "."}
		}
		return Hint{call(station.Tower, strings.TrimPrefix(e.readyCall(p), "report ")), "Au point d'arrêt, avant d'entrer sur la piste."}
	case PhLineup:
		if e.Aligned(p) {
			return Hint{call(station.Tower, "ready for departure"), "Aligné et prêt à décoller."}
		}
		return Hint{"", "Aligne-toi et attends l'autorisation de décoller."}
	case PhTakeoff:
		if o.Ground {
			return Hint{"", "Décolle."}
		}
		return Hint{call(station.Tower, "airborne"), "Annonce le décollage."}
	case PhDep:
		if p.IFR.On {
			return Hint{"", "Vol aux instruments : suis la route, le contrôle t'appellera."}
		}
		return Hint{cs + ", leaving your frequency", "Quand tu quittes la zone du terrain."}
	case PhInbound:
		if pt := e.F.Point(p.Via); pt != nil {
			return Hint{call(station.Tower, "point "+pt.Name), "À dire en passant " + pt.Name + "."}
		}
		if p.Overhead {
			return Hint{call(station.Tower, "initial runway "+arr), "À 5 milles, dans l'axe de la piste."}
		}
		if p.Vector || p.IFR.App != "" {
			return Hint{"", "Suis les caps donnés."}
		}
		if h, ok := reportHint(p.Last, func(s string) string { return call(station.Tower, s) }, arr); ok {
			return h
		}
		return Hint{call(station.Tower, fmt.Sprintf("%s %s, runway %s", phrase.Miles(v.Len()), phrase.Cardinal(v.Hdg()), arr)), "Annonce ta position."}
	case PhPattern:
		if p.IFR.App != "" && !p.IFR.Fix {
			return Hint{call(station.Approach, "established runway "+arr), "Une fois dans l'axe."}
		}
		if p.Pending == "landing" {
			return Hint{"", "Continue l'approche et attends l'autorisation."}
		}
		if h, ok := reportHint(p.Last, func(s string) string { return call(station.Tower, s) }, arr); ok {
			return h
		}
		leg, d := o.Leg(e.F, arr)
		switch {
		case leg == "final" && d < 6*geo.Nm:
			return Hint{call(station.Tower, fmt.Sprintf("%s final runway %s", phrase.Miles(d), arr)), "Annonce la finale."}
		case leg == "base":
			return Hint{call(station.Tower, "base, gear down"), "Annonce l'étape de base."}
		case leg == "downwind" || p.Circuits:
			return Hint{call(station.Tower, "downwind runway "+arr), "Travers de la tour, en vent arrière."}
		}
		return Hint{call(station.Tower, "final runway "+arr), "Quand tu es en finale."}
	case PhCleared:
		return Hint{"", "Tu es autorisé. Si l'approche est mauvaise : « " + cs + ", going around »."}
	case PhRollout:
		if o.OnRunway(e.F) {
			return Hint{"", "Dégage la piste par la prochaine sortie."}
		}
		return Hint{call(station.Ground, "runway vacated"), "Quand la piste est dégagée."}
	}
	return Hint{}
}

var reReport = regexp.MustCompile(`report (downwind|base|final|\d+ mile final|5 mile initial|initial|10 miles|high key|low key|established)`)

// reportHint repeats the report requested by ATC.
func reportHint(last string, call func(string) string, rwy string) (Hint, bool) {
	m := reReport.FindStringSubmatch(last)
	if m == nil {
		return Hint{}, false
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
	return Hint{call(s), why}, true
}

// sideHint prompts what comes next with the carrier or the AWACS.
func (e *Engine) sideHint() (Hint, bool) {
	p := e.Side[station.Boat]
	ship, o := e.carrier(), e.Tr.Own
	if ship == nil || o == nil {
		return Hint{}, false
	}
	ph, cs := e.CV.Phase, e.Pilots["own"].Callsign
	if p == nil || ph == "" || ph == CvLaunch || ph == CvDeck {
		d := o.Pos.Sub(ship.Pos).Len()
		if d < 300 && math.Abs(o.GS-ship.GS) < 25 && ph != CvDeck {
			if ph == CvLaunch {
				return Hint{cs + ", airborne", "Après le catapultage."}, true
			}
			return Hint{"Carrier Tower, " + cs + ", request launch", "Demande le catapultage."}, true
		}
		// At sea, far from any airfield: we return to the boat.
		if own := e.Pilots["own"]; own.Contacted || o.Ground || d > 60*geo.Nm || o.Pos.Sub(e.F.Center()).Len() < d {
			return Hint{}, false
		}
		return Hint{fmt.Sprintf("Marshal, %s, %s, inbound for recovery", cs, phrase.Miles(d)), "Premier appel au porte-avions."}, true
	}
	if e.Now().Sub(p.LastAt) < 45*time.Second && !p.LastAt.Before(p.TalkAt) && strings.Contains(p.Last, "contact ") {
		return Hint{ReadbackText(p.Last) + ", " + cs, "Répète, puis change de fréquence."}, true
	}
	switch ph {
	case CvHold:
		return Hint{"Carrier Tower, " + cs + ", see you at 10", "Quand tu vois le bateau, à 10 milles."}, true
	case CvCharlie:
		if d, _ := Astern(ship, o.Pos, shipHdg(ship)); d > geo.Nm {
			return Hint{cs + ", initial", "À 3 milles derrière le bateau, 800 pieds."}, true
		}
		return Hint{cs + ", abeam, gear down", "Par le travers du pont, en vent arrière."}, true
	case CvMarshal:
		if e.Now().Before(e.CV.Push.Add(-time.Minute)) {
			return Hint{cs + fmt.Sprintf(", established angels %d", e.CV.Angels), "Une fois dans l'attente."}, true
		}
		return Hint{cs + ", commencing", "À l'heure d'approche donnée."}, true
	case CvApproach:
		if o.AltFt > 4500 {
			return Hint{cs + ", platform", "En passant 5000 pieds."}, true
		}
		return Hint{"", "Suis les caps et l'altitude. Appelle la balle à trois quarts de mille."}, true
	case CvBall:
		return Hint{"", "Garde la balle au centre jusqu'au pont."}, true
	}
	return Hint{}, true
}

// ---- Phraseology grade -----------------------------------------------------

// Grade marks a pilot message, out of 10.
type Grade struct {
	Score int      `json:"score"`
	Tips  []string `json:"tips"`
	Keys  []string `json:"keys"`            // categories, for the debriefing
	Echo  bool     `json:"echo,omitempty"`  // reply to an instruction
	First bool     `json:"first,omitempty"` // first call
	Again bool     `json:"again,omitempty"` // request to say again
}

func (g *Grade) lose(n int, key, tip string) {
	g.Score = max(0, g.Score-n)
	g.Tips, g.Keys = append(g.Tips, tip), append(g.Keys, key)
}

var FaultNames = map[string]string{
	"incompris": "Message non compris", "indicatif": "Indicatif oublié", "station": "Station non nommée au premier appel",
	"collationnement": "Collationnement incomplet", "mots": "Mots non standard", "long": "Message trop long",
}

// Common words to replace. Reference: ICAO Manual of Radiotelephony.
var looseWords = []struct {
	re  *regexp.Regexp
	tip string
}{
	{phrase.RegexpMust(`\b(ok|okay|yeah|yep|yes)\b`), "Dis « affirm », « roger » ou « wilco », pas « yes » ni « OK »."},
	{phrase.RegexpMust(`\b(no|nope)\b`), "Dis « negative », pas « no »."},
	{phrase.RegexpMust(`\bover and out\b|\bten four\b|\b10 4\b`), "« Over and out » ne se dit pas : ton indicatif suffit."},
	{phrase.RegexpMust(`\b(i want|i would like|i d like|can i|could i|may i|can you|could you|i need|i wanna)\b`), "Dis « request », suivi de ta demande."},
	{phrase.RegexpMust(`\b(please|hello|hi|hey|thanks|thank you|bye)\b`), "Pas de formule de politesse, la fréquence est partagée."},
	{phrase.RegexpMust(`\b(um+|uh+|euh|er)\b`), "Prépare ta phrase avant d'appuyer sur le bouton."},
}

// digitsOf keeps the items whose readback is mandatory.
var reMust = regexp.MustCompile(`runway (\d\d[LRC]?)|heading (\d{3})|(?:climb and maintain|descend and maintain|climb|descend|maintain|altitude) (?:flight level )?(\d+)|squawk (\d{4})`)

var reTen = strings.NewReplacer("runway ", "piste ", "heading ", "cap ", "squawk ", "code ", "climb ", "altitude ", "descend ", "altitude ", "maintain ", "altitude ", "flight level", "niveau")

// grade marks text; last is the instruction to read back, empty if there is none.
func (p *Pilot) grade(text string, q nlu.Parsed, last string, first bool) Grade {
	g := Grade{Score: 10, Echo: last != "" && !q.Request && q.Intent != "sayagain", First: first, Again: q.Intent == "sayagain"}
	t := nlu.PlainText(text)
	if q.Score < 0.55 && last == "" {
		g.lose(5, "incompris", "Ogma n'a pas compris. Fais plus court : indicatif, puis demande.")
	}
	if q.Callsign == "" {
		g.lose(3, "indicatif", "Donne ton indicatif : « "+p.Callsign+" ».")
	}
	if first && q.Station == nil && q.Svc == "" && !nlu.ReMagic.MatchString(t) && !nlu.ReMarshal.MatchString(t) && !nlu.ReBoat.MatchString(t) && !nlu.ReBoatApp.MatchString(t) {
		g.lose(1, "station", "Au premier appel, nomme la station.")
	}
	if last != "" && !q.Request {
		var miss []string
		for _, m := range reMust.FindAllStringSubmatch(stripAgain(last), -1) {
			v := m[1] + m[2] + m[3] + m[4]
			said := strings.ReplaceAll(q.Norm, " ", "")
			alt := strings.TrimLeft(strings.TrimRight(v, "LRC"), "0")
			if m[3] != "" && strings.HasSuffix(v, "000") {
				alt = strings.TrimSuffix(v, "000")
			}
			if alt != "" && !strings.Contains(said, alt) {
				if x := reTen.Replace(m[0]); !slices.Contains(miss, x) {
					miss = append(miss, x)
				}
			}
		}
		if len(miss) > 0 {
			g.lose(min(2*len(miss), 5), "collationnement", "Répète aussi : "+strings.Join(miss, ", ")+".")
		}
	}
	for _, x := range looseWords {
		if x.re.MatchString(t) {
			g.lose(1, "mots", x.tip)
		}
	}
	if len(strings.Fields(t)) > 32 {
		g.lose(1, "long", "Message long : fais-en deux.")
	}
	return g
}
