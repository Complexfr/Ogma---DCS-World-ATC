package main

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Mode école : la prochaine phrase à dire, puis la note de ce qui a été dit.

// reItem relève ce qu'un pilote doit répéter dans une consigne.
var reItem = regexp.MustCompile(`start-up approved|taxi to (?:holding point \w+|parking|\w+)|hold short|hold position|line up and wait|cross runway|` +
	`cleared (?:for takeoff|to land|touch and go|low approach|(?:for the )?option|[\w ]+ approach|to [A-Z][\w-]+(?: [A-Z][\w-]+)*)|go around|` +
	`runway (?:in use )?\d\d[LRC]?|(?:turn (?:left|right) )?(?:fly )?heading \d{3}|(?:climb and maintain|descend and maintain|climb|descend|maintain|altitude) (?:\d+ feet|flight level \d+)|` +
	`squawk (?:\d{4}(?: ident)?|ident)|(?:QNH|QFE|altimeter) [\d.]+|contact .+? on [\d.]+\d|report [\w ]+`)

var reIdle = regexp.MustCompile(`^report (?:ready|runway vacated|leaving|when|established)`)

var rePressItem = regexp.MustCompile(`^(?:QNH|QFE|altimeter) `)

// readbackText est le collationnement attendu d'un message de l'ATC.
func readbackText(last string) string {
	var l []string
	rwy, press := false, false
	for _, x := range reItem.FindAllString(stripAgain(last), -1) {
		if strings.HasPrefix(x, "report ") {
			continue // un « wilco » suffit
		}
		if strings.HasPrefix(x, "contact ") {
			x = strings.TrimPrefix(x, "contact ")
		}
		if rePressItem.MatchString(x) { // une seule unité suffit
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

// Hint est la phrase soufflée au pilote.
type Hint struct {
	Say string `json:"say"` // en anglais, vide s'il n'y a rien à dire
	Why string `json:"why"` // en français
}

// Due est vrai quand le dernier message de l'ATC attend un collationnement.
func (p *Pilot) due(now time.Time) bool {
	return p.lastKind != "" && !p.lastAt.Before(p.talkAt) && now.Sub(p.lastAt) < 45*time.Second && readbackText(p.last) != ""
}

// Hint propose la prochaine phrase, dans la langue de la position.
func (e *Engine) Hint(p *Pilot) Hint {
	if h, ok := e.sideHint(); ok {
		return h // en anglais
	}
	h := e.fieldHint(p)
	if e.French {
		h.Say, h.Why = frSay(h.Say, p.Callsign), frTips.Replace(h.Why)
	}
	return h
}

func (e *Engine) fieldHint(p *Pilot) Hint {
	cs, now := p.Callsign, e.Now()
	call := func(svc, s string) string {
		if p.Svc == "" && !p.greeted || p.Svc != "" && (p.Svc != svc || !p.greeted) || p.sent == svc {
			return e.station(p, svc) + ", " + cs + ", " + s
		}
		return cs + ", " + s
	}
	if p.confirm != nil && now.Sub(p.lastAt) < 40*time.Second {
		return Hint{"Affirm, " + cs, "Il demande une confirmation. Sinon : « negative », puis ta demande."}
	}
	if p.IFR.Talk && p.IFR.App == appRadar {
		return Hint{"", "Approche radar : suis les caps sans répondre."}
	}
	if p.due(now) {
		s := readbackText(p.last)
		return Hint{strings.ToUpper(s[:1]) + s[1:] + ", " + cs, "Répète la consigne."}
	}
	if p.sent != "" && p.sent != p.Svc && now.Sub(p.told["handoff"]) < 10*time.Minute {
		s := "with you"
		if p.sent == svcTower && p.Phase == phHold || p.sent == svcTower && p.Phase == phTaxi {
			s = strings.TrimPrefix(e.readyCall(p), "report ")
		} else if p.sent == svcGround {
			s = "runway vacated"
		}
		f := e.F.FreqText(svcTower)
		if routeSvc(p.sent) {
			f = mhz(e.zone(p).freqs(p.sent)[:1])
		} else {
			f = e.F.FreqText(p.sent)
		}
		return Hint{e.station(p, p.sent) + ", " + cs + ", " + s, "Passe sur " + e.dial(e.station(p, p.sent), f) + ", puis appelle."}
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
	case phNew, phLeft:
		if o.Ground {
			if p.Phase == phLeft {
				return Hint{}
			}
			return Hint{call(svcGround, "request start-up"), "Demande la mise en route."}
		}
		svc := svcTower
		if v.Len() > 20*nm {
			svc = svcApproach
		}
		if v.Len() > 60*nm || p.Phase == phLeft && v.Len() > 25*nm {
			return Hint{"", "En route. Appelle l'approche vers 40 milles du terrain."}
		}
		return Hint{call(svc, fmt.Sprintf("%s %s, inbound for landing", miles(v.Len()), cardinal(v.Hdg()))), "Annonce ta position et ta demande."}
	case phStart:
		return Hint{call(svcGround, "request taxi"), "Moteurs en route, prêt à rouler."}
	case phTaxi, phHold:
		if p.Pending == "takeoff" {
			return Hint{"", "Attends l'autorisation de la tour."}
		}
		if o.Pos.Sub(e.holdPos(p, p.dep(e))).Len() > 150 && p.Phase == phTaxi {
			return Hint{"", "Roule jusqu'au point d'arrêt de la piste " + p.dep(e) + "."}
		}
		return Hint{call(svcTower, strings.TrimPrefix(e.readyCall(p), "report ")), "Au point d'arrêt, avant d'entrer sur la piste."}
	case phLineup:
		if e.aligned(p) {
			return Hint{call(svcTower, "ready for departure"), "Aligné et prêt à décoller."}
		}
		return Hint{"", "Aligne-toi et attends l'autorisation de décoller."}
	case phTakeoff:
		if o.Ground {
			return Hint{"", "Décolle."}
		}
		return Hint{call(svcTower, "airborne"), "Annonce le décollage."}
	case phDep:
		if p.IFR.On {
			return Hint{"", "Vol aux instruments : suis la route, le contrôle t'appellera."}
		}
		return Hint{cs + ", leaving your frequency", "Quand tu quittes la zone du terrain."}
	case phInbound:
		if pt := e.F.Point(p.via); pt != nil {
			return Hint{call(svcTower, "point "+pt.Name), "À dire en passant " + pt.Name + "."}
		}
		if p.Overhead {
			return Hint{call(svcTower, "initial runway "+arr), "À 5 milles, dans l'axe de la piste."}
		}
		if p.Vector || p.IFR.App != "" {
			return Hint{"", "Suis les caps donnés."}
		}
		if h, ok := reportHint(p.last, func(s string) string { return call(svcTower, s) }, arr); ok {
			return h
		}
		return Hint{call(svcTower, fmt.Sprintf("%s %s, runway %s", miles(v.Len()), cardinal(v.Hdg()), arr)), "Annonce ta position."}
	case phPattern:
		if p.IFR.App != "" && !p.IFR.Fix {
			return Hint{call(svcApproach, "established runway "+arr), "Une fois dans l'axe."}
		}
		if p.Pending == "landing" {
			return Hint{"", "Continue l'approche et attends l'autorisation."}
		}
		if h, ok := reportHint(p.last, func(s string) string { return call(svcTower, s) }, arr); ok {
			return h
		}
		leg, d := o.Leg(e.F, arr)
		switch {
		case leg == "final" && d < 6*nm:
			return Hint{call(svcTower, fmt.Sprintf("%s final runway %s", miles(d), arr)), "Annonce la finale."}
		case leg == "base":
			return Hint{call(svcTower, "base, gear down"), "Annonce l'étape de base."}
		case leg == "downwind" || p.Circuits:
			return Hint{call(svcTower, "downwind runway "+arr), "Travers de la tour, en vent arrière."}
		}
		return Hint{call(svcTower, "final runway "+arr), "Quand tu es en finale."}
	case phCleared:
		return Hint{"", "Tu es autorisé. Si l'approche est mauvaise : « " + cs + ", going around »."}
	case phRollout:
		if o.onRunway(e.F) {
			return Hint{"", "Dégage la piste par la prochaine sortie."}
		}
		return Hint{call(svcGround, "runway vacated"), "Quand la piste est dégagée."}
	}
	return Hint{}
}

var reReport = regexp.MustCompile(`report (downwind|base|final|\d+ mile final|5 mile initial|initial|10 miles|high key|low key|established)`)

// reportHint reprend le compte rendu demandé par l'ATC.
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

// sideHint souffle la suite avec le porte-avions ou l'AWACS.
func (e *Engine) sideHint() (Hint, bool) {
	p := e.Side[svcBoat]
	ship, o := e.carrier(), e.Tr.Own
	if ship == nil || o == nil {
		return Hint{}, false
	}
	ph, cs := e.CV.Phase, e.Pilots["own"].Callsign
	if p == nil || ph == "" || ph == cvLaunch || ph == cvDeck {
		d := o.Pos.Sub(ship.Pos).Len()
		if d < 300 && math.Abs(o.GS-ship.GS) < 25 && ph != cvDeck {
			if ph == cvLaunch {
				return Hint{cs + ", airborne", "Après le catapultage."}, true
			}
			return Hint{"Carrier Tower, " + cs + ", request launch", "Demande le catapultage."}, true
		}
		// En mer, loin d'un terrain : on revient au bateau.
		if own := e.Pilots["own"]; own.contacted || o.Ground || d > 60*nm || o.Pos.Sub(e.F.Center()).Len() < d {
			return Hint{}, false
		}
		return Hint{fmt.Sprintf("Marshal, %s, %s, inbound for recovery", cs, miles(d)), "Premier appel au porte-avions."}, true
	}
	if e.Now().Sub(p.lastAt) < 45*time.Second && !p.lastAt.Before(p.talkAt) && strings.Contains(p.last, "contact ") {
		return Hint{readbackText(p.last) + ", " + cs, "Répète, puis change de fréquence."}, true
	}
	switch ph {
	case cvHold:
		return Hint{"Carrier Tower, " + cs + ", see you at 10", "Quand tu vois le bateau, à 10 milles."}, true
	case cvCharlie:
		if d, _ := astern(ship, o.Pos, shipHdg(ship)); d > nm {
			return Hint{cs + ", initial", "À 3 milles derrière le bateau, 800 pieds."}, true
		}
		return Hint{cs + ", abeam, gear down", "Par le travers du pont, en vent arrière."}, true
	case cvMarshal:
		if e.Now().Before(e.CV.Push.Add(-time.Minute)) {
			return Hint{cs + fmt.Sprintf(", established angels %d", e.CV.Angels), "Une fois dans l'attente."}, true
		}
		return Hint{cs + ", commencing", "À l'heure d'approche donnée."}, true
	case cvApproach:
		if o.AltFt > 4500 {
			return Hint{cs + ", platform", "En passant 5000 pieds."}, true
		}
		return Hint{"", "Suis les caps et l'altitude. Appelle la balle à trois quarts de mille."}, true
	case cvBall:
		return Hint{"", "Garde la balle au centre jusqu'au pont."}, true
	}
	return Hint{}, true
}

// ---- Note de phraséologie --------------------------------------------------

// Grade note un message du pilote, sur 10.
type Grade struct {
	Score int      `json:"score"`
	Tips  []string `json:"tips"`
	Keys  []string `json:"keys"`            // catégories, pour le bilan
	Echo  bool     `json:"echo,omitempty"`  // réponse à une consigne
	First bool     `json:"first,omitempty"` // premier appel
	Again bool     `json:"again,omitempty"` // demande de répéter
}

func (g *Grade) lose(n int, key, tip string) {
	g.Score = max(0, g.Score-n)
	g.Tips, g.Keys = append(g.Tips, tip), append(g.Keys, key)
}

var faultNames = map[string]string{
	"incompris": "Message non compris", "indicatif": "Indicatif oublié", "station": "Station non nommée au premier appel",
	"collationnement": "Collationnement incomplet", "mots": "Mots non standard", "long": "Message trop long",
}

// Mots courants à remplacer. Repères : Manuel de radiotéléphonie de l'OACI.
var looseWords = []struct {
	re  *regexp.Regexp
	tip string
}{
	{regexpMust(`\b(ok|okay|yeah|yep|yes)\b`), "Dis « affirm », « roger » ou « wilco », pas « yes » ni « OK »."},
	{regexpMust(`\b(no|nope)\b`), "Dis « negative », pas « no »."},
	{regexpMust(`\bover and out\b|\bten four\b|\b10 4\b`), "« Over and out » ne se dit pas : ton indicatif suffit."},
	{regexpMust(`\b(i want|i would like|i d like|can i|could i|may i|can you|could you|i need|i wanna)\b`), "Dis « request », suivi de ta demande."},
	{regexpMust(`\b(please|hello|hi|hey|thanks|thank you|bye)\b`), "Pas de formule de politesse, la fréquence est partagée."},
	{regexpMust(`\b(um+|uh+|euh|er)\b`), "Prépare ta phrase avant d'appuyer sur le bouton."},
}

// digitsOf garde les éléments à répéter obligatoirement.
var reMust = regexp.MustCompile(`runway (\d\d[LRC]?)|heading (\d{3})|(?:climb and maintain|descend and maintain|climb|descend|maintain|altitude) (?:flight level )?(\d+)|squawk (\d{4})`)

var reTen = strings.NewReplacer("runway ", "piste ", "heading ", "cap ", "squawk ", "code ", "climb ", "altitude ", "descend ", "altitude ", "maintain ", "altitude ", "flight level", "niveau")

// grade note text ; last est la consigne à répéter, vide s'il n'y en a pas.
func (p *Pilot) grade(text string, q Parsed, last string, first bool) Grade {
	g := Grade{Score: 10, Echo: last != "" && !q.Request && q.Intent != "sayagain", First: first, Again: q.Intent == "sayagain"}
	t := plainText(text)
	if q.Score < 0.55 && last == "" {
		g.lose(5, "incompris", "Ogma n'a pas compris. Fais plus court : indicatif, puis demande.")
	}
	if q.Callsign == "" {
		g.lose(3, "indicatif", "Donne ton indicatif : « "+p.Callsign+" ».")
	}
	if first && q.Station == nil && q.Svc == "" && !reMagic.MatchString(t) && !reMarshal.MatchString(t) && !reBoat.MatchString(t) && !reBoatApp.MatchString(t) {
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
