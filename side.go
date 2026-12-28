package main

import (
	"math"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Stations sans terrain : AWACS et porte-avions. Leur contact est indépendant de
// celui de l'ATC : on parle à la tour sur une radio, à l'AWACS sur l'autre.
const (
	svcAwacs   = "awacs"
	svcMarshal = "marshal"
	svcBoat    = "boat"   // tour du porte-avions, puis officier d'appontage
	svcBoatApp = "catcca" // approche du porte-avions, Case II et III
)

var sideSvcs = []string{svcAwacs, svcMarshal, svcBoat, svcBoatApp, svcJtac, svcRange}

var sideNames = map[string]string{svcAwacs: "Magic", svcMarshal: "Marshal", svcBoat: "Carrier Tower", svcBoatApp: "Carrier Approach", svcJtac: "Warrior", svcRange: "Range Control"}

func sideSvc(svc string) bool { return sideNames[svc] != "" }

// sideFreqs : fréquences choisies par Ogma, à l'écart des autres sur chaque théâtre.
var sideFreqs = func() map[string]map[string][]float64 {
	m := map[string]map[string][]float64{}
	for _, z := range zones {
		if z.Old || m[z.Map] != nil {
			continue
		}
		m[z.Map] = map[string][]float64{}
		for i, svc := range sideSvcs {
			d := float64(i) * 0.5
			m[z.Map][svc] = []float64{pickFreq(z.Map, 141.05+d), pickFreq(z.Map, 265.05+d)}
		}
	}
	return m
}()

// sideListener cherche la station sans terrain qui écoute l'une des fréquences.
func (e *Engine) sideListener(tuned []float64) string {
	for _, svc := range append(slices.Clip(sideSvcs), svcGuard) {
		for _, x := range e.stationFreqs(svc) {
			if slices.ContainsFunc(tuned, func(t float64) bool { return math.Abs(x-t) < 0.012 }) {
				return svc
			}
		}
	}
	return ""
}

var (
	reMagic   = regexp.MustCompile(`\b(magic|magick|majic|magique|awacs|a wax|overlord|over lord|wizard|focus|dark ?star)\b`)
	reMarshal = regexp.MustCompile(`\b(marshal|marshall|martial|marshals|marcial)\b`)
	reBoat    = regexp.MustCompile(`\b(carrier|career|boat|mother) tower\b|\b(air boss|paddles)\b`)
	reGuard   = regexp.MustCompile(`\b(on guard|guard frequency)\b`)
	reBoatApp = regexp.MustCompile(`\b(carrier|career|boat|mother) approach\b`)
)

func plainText(s string) string {
	return strings.TrimSpace(strings.Join(strings.Fields(reClean.ReplaceAllString(reDot.ReplaceAllString(strings.ToLower(s), " $1"), " ")), " "))
}

// addressed dit à quelle station sans terrain s'adresse un message, quand les
// fréquences ne comptent pas.
func (e *Engine) addressed(text string) string {
	if sideFreqs[e.F.Map] == nil {
		return ""
	}
	t := plainText(text)
	if e.said != "" {
		if x := fromFrenchSide(svcAwacs, e.said); x != "" {
			t = x
		}
	}
	w := strings.Fields(t)
	head := strings.Join(w[:min(len(w), 7)], " ")
	switch {
	case reBoatApp.MatchString(head):
		return svcBoatApp
	case reGuard.MatchString(t):
		return svcGuard
	case reBoat.MatchString(head):
		return svcBoat
	case reJtac.MatchString(head):
		return svcJtac
	case reRange.MatchString(head):
		return svcRange
	case reMarshal.MatchString(head):
		return svcMarshal
	case reMagic.MatchString(head), e.Awacs != "" && strings.Contains(head+" ", strings.ToLower(e.Awacs)+" "):
		return svcAwacs
	}
	q := Parsed{}
	normalize(text, e.names(), e.F, &q)
	if q.Station != nil || q.Svc != "" {
		return ""
	}
	if in := pickOrder(awacsOrders, t, 0); in == "dope" || in == "picture" || in == "declare" {
		return svcAwacs
	}
	if e.said != "" && e.sideLast != "" {
		if x := fromFrenchSide(e.sideLast, e.said); x != "" {
			t = x
		}
	}
	if e.sideLast != "" && e.Now().Sub(e.sideAt) < 90*time.Second && pickOrder(ordersOf(e.sideLast), t, 0) != "" {
		return e.sideLast
	}
	return ""
}

func (e *Engine) names() string {
	if p := e.Pilots["own"]; p != nil {
		return p.accepted()
	}
	return ""
}

// order est une demande faite à une station sans terrain.
type order struct {
	intent string
	re     *regexp.Regexp
	say    []saying
}

func od(intent, re, say string) order {
	o := order{intent: intent, re: regexp.MustCompile(re)}
	for _, x := range strings.Split(say, ";") {
		if x != "" {
			o.say = append(o.say, saying{x, intent, soundsOf(x)})
		}
	}
	return o
}

func ordersOf(svc string) []order {
	if svc == svcGuard {
		return guardOrders
	}
	switch svc {
	case svcAwacs:
		return awacsOrders
	case svcJtac:
		return jtacOrders
	case svcRange:
		return rangeOrders
	}
	return boatOrders
}

// pickOrder reconnaît une demande par ses mots, puis par le son. limit est
// l'écart de son toléré ; 0 : les mots seulement.
func pickOrder(l []order, t string, limit float64) string {
	for _, o := range l {
		if o.re.MatchString(t) {
			return o.intent
		}
	}
	w := strings.Fields(t)
	best, in := limit, ""
	for i := range w {
		var s []sound
		for j := i; j < len(w) && j < i+6; j++ {
			s = append(s, soundsOf(w[j])...)
			for _, o := range l {
				for _, y := range o.say {
					if d := len(y.s) - len(s); d > 4 || d < -4 {
						continue
					}
					if g := short(len(y.s), soundGap(s, y.s)); g < best {
						best, in = g, o.intent
					}
				}
			}
		}
	}
	return in
}

// ownStation : station sans porte-avions, avec son propre contact.
func ownStation(svc string) bool {
	return svc == svcAwacs || svc == svcGuard || svc == svcJtac || svc == svcRange
}

// sidePilot donne le contact avec une station sans terrain.
func (e *Engine) sidePilot(svc string) *Pilot {
	id := svcBoat
	if ownStation(svc) {
		id = svc
	}
	p := e.Side[id]
	if p == nil {
		p = &Pilot{ID: id, told: map[string]time.Time{}, visual: map[string]time.Time{}, mates: map[string]time.Time{}}
		e.Side[id] = p
	}
	if own := e.Pilots["own"]; own != nil {
		p.Names, p.Crew, p.Flight = own.Names, own.Crew, own.Flight
		if p.Callsign == "" {
			p.Callsign = own.Callsign
		}
	}
	return p
}

// HearSide traite un message fait à une station sans terrain. Renvoie une
// explication si elle n'existe pas dans cette mission.
// infoAsk : informations que n'importe quelle station peut donner.
var infoAsk = map[string]bool{"altimeter": true, "wind": true, "info": true, "transq": true, "freqq": true}

var reInfoAsk = regexpMust(`^(?:say|says|request\w*|what\w*|which|confirm|give|can|need)\b.*\b(?:altimeter|runway|wind|weather|visibility|transition|frequency|information)\b|^runway in use$`)

func (e *Engine) HearSide(svc, text string) string {
	if !ownStation(svc) && e.carrier() == nil {
		return "aucun porte-avions visible dans cette mission"
	}
	raw := text
	if e.said != "" {
		raw = e.said
		if x := fromFrenchSide(svc, e.said); x != "" {
			text = x
		}
		e.said = ""
	}
	if !e.inReach(svc) {
		return tooFar
	}
	p := e.sidePilot(svc)
	if p.Svc != svc {
		p.Svc, p.greeted = svc, false
	}
	q := Parsed{}
	q.Norm = normalize(text, p.accepted(), e.F, &q)
	if q.Callsign != "" {
		p.Callsign = q.Callsign
	}
	e.objected(p, map[bool]string{true: "negative"}[strings.HasPrefix(q.Norm, "negative") || strings.HasPrefix(q.Norm, "disregard")])
	first := !p.greeted && !(svc == svcAwacs && e.Awacs != "" && strings.Contains(plainText(text), strings.ToLower(e.Awacs)))
	p.contacted, e.sideLast, e.sideAt = true, svc, e.Now()
	if svc != svcGuard && e.presetTalk(p, q.Norm, text, raw) {
		return ""
	}
	t := plainText(text)
	in := pickOrder(ordersOf(svc), t, 0.3)
	if in == "" {
		if x, sure := learned.find(svc, q.Norm); sure {
			in, p.taught = x, taught{q.Norm, x, e.Now()}
		}
	} else if in != "ack" && in != "ball" {
		defer e.understood(p, in)
	}
	e.weakNote(p, svc)
	defer func() { p.pre = "" }()
	if done, why := e.authHear(p, svc, raw, in, func() { e.HearSide(svc, text) }); done {
		return why
	}
	if r := parse(text, p.accepted(), nil, e.F); (in == "" || ownStation(svc) && reInfoAsk.MatchString(r.Norm)) && svc != svcGuard && infoAsk[r.Intent] && r.Score >= sureScore && (r.Request || len(strings.Fields(r.Norm)) < 12) && !(e.Now().Sub(p.lastAt) < 40*time.Second && reDigits.MatchString(r.Norm)) {
		p.misses = 0
		e.act(p, r) // QNH, vent, piste, fréquence : toutes les stations les donnent
		return ""
	}
	if q.Score = 1; in == "" && !(e.Now().Sub(p.lastAt) < 20*time.Second && p.last != "") {
		q.Score = 0
	}
	p.talkAt, p.said = e.Now(), raw
	if in != "ball" && in != "ack" {
		e.Grade(p, p.grade(text, q, "", first))
	}
	if in == "" {
		p.misses++
		e.Miss(p, text, q.Norm)
		e.notGot(p, q.Norm)
		if e.Now().Sub(p.lastAt) < 20*time.Second && p.last != "" && p.misses < 2 {
			return "" // collationnement
		}
		if svc == svcGuard {
			return "" // fréquence partagée : ne répondre qu'à une détresse reconnue
		}
		switch svc {
		case svcJtac:
			e.say(p, "", "", "say again, ready for 9 line, in hot or off")
		case svcRange:
			e.say(p, "", "", "say again, range entry, in hot, off or complete")
		case svcAwacs:
			e.say(p, "", "", "say again, bogey dope, picture, declare or vector")
		default:
			e.say(p, "", "", "say again")
		}
		return ""
	}
	p.misses = 0
	e.did(in)
	switch in {
	case "sayagain":
		if p.last != "" {
			e.say(p, "", "", "I say again, %s", stripAgain(p.last))
			return ""
		}
		e.say(p, "", "", "pass your message")
	case "ack":
	case "radiocheck":
		if svc == svcGuard {
			e.guard(p, in)
			return ""
		}
		e.say(p, "", "", "%s", e.readability(p))
	default:
		switch svc {
		case svcGuard:
			if in == "mayday" && reEject.MatchString(t) && !e.lastAt.IsZero() {
				e.markDown(e.lastPos)
			}
			e.guard(p, in)
		case svcAwacs:
			e.awacs(p, in, q.Norm)
		case svcJtac:
			e.jtac(p, in)
		case svcRange:
			e.rangeCtl(p, in)
		default:
			e.boat(p, in, t)
		}
	}
	return ""
}

func (e *Engine) sideTick() {
	if e.Tr.Own == nil {
		return
	}
	e.lastPos, e.lastAt = e.Tr.Own.Pos, e.Now()
	for _, p := range e.Side {
		if !p.contacted {
			continue
		}
		quiet := e.Now().Sub(p.lastAt) > 5*time.Second
		switch p.ID {
		case svcAwacs:
			e.alertWatch(p, quiet)
			e.missionTick(p, quiet)
			e.awacsWatch(p, quiet)
		case svcBoat:
			e.boatWatch(p, quiet)
		case svcRange:
			e.rangeWatch(p, quiet)
		}
	}
}
