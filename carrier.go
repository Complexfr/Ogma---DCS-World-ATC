package main

import (
	"fmt"
	"math"
	"regexp"
	"time"
)

// Porte-avions : Case I à vue, Case II (attente derrière le bateau, puis circuit
// à vue), Case III de nuit ou par mauvais temps, guidé jusqu'aux trois quarts de
// nautique. Repères : guide Supercarrier de DCS.

const (
	cvHold     = "hold"     // Case I : attente à la verticale
	cvCharlie  = "charlie"  // Case I : autorisé dans le circuit
	cvMarshal  = "marshal"  // Case II et III : attente derrière le bateau
	cvApproach = "approach" // descente et guidage
	cvBall     = "ball"
	cvBolter   = "bolter"
	cvDeck     = "deck"
	cvLaunch   = "launch"
)

type Boat struct {
	pass   Pass // passe en cours, pour la note de l'officier d'appontage
	Case   int
	Phase  string
	Angels int
	Push   time.Time
	said   int // dernier nautique annoncé
}

var boatOrders = []order{
	od("emergency", `\b(mayday|emergency|pan pan|bingo|minimum fuel|low state)\b`, "declaring emergency"),
	od("ball", `\b(ball|bowl|bull|boll|clara|clera)\b`, "hornet ball;ball;tomcat ball"),
	od("bolter", `\b(bolter\w*|wav\w* off|going around|go around)\b`, "bolter;waving off"),
	od("platform", `\b(platform|plat form|flat form)\b`, "platform"),
	od("commence", `\b(commenc\w+|comments|pushing|push|starting (the )?approach|leaving (the )?(stack|marshal))\b`, "commencing;commencing approach;pushing"),
	od("see10", `\b(see|sea|c|seeing) (you|u|me|ya) (at|a|in|and|to)? ?(10|ten|den)\b|\bship in sight\b|\b(boat|carrier|mother) in sight\b`, "see you at ten;ship in sight"),
	od("abeam", `\b(abeam|a beam|beam|a ?bean|ababa)\b|abm\b`, "abeam;abeam gear down"),
	od("break", `\b(initial|break\w*|kiss off|in the break|downwind)\b`, "initial;break;in the break;kiss off"),
	od("launch", `\b(launch|catapult|cat (shot|1|2|3|4|one|two|three|four)|ready for (departure|takeoff)|request (taxi|departure)|take ?off)\b`, "request launch;ready for launch;catapult"),
	od("airborne", `\b(airborne|kilo|passing)\b`, "airborne"),
	od("established", `\b(established|in marshal|holding|in the stack|established in marshal)\b`, "established in marshal;holding"),
	od("overhead", `\b(over ?head|over the (ship|boat)|charlie)\b`, "overhead;overhead angels two"),
	od("cancel", `\b(cancel\w*|abort\w*|leaving|good ?day|diverting|divert)\b`, "cancel recovery;leaving frequency"),
	od("inbound", `\b(inbound|in bound|recover\w*|landing|to land|recovery|marking|case (1|2|3|one|two|three)|with you|check\w* in|hello)\b`, "inbound;inbound for recovery;request recovery;checking in"),
	od("deck", `\b(on deck|trapped|on the deck|aboard)\b`, "on deck"),
	od("sayagain", `\bsay again\b|\brepeat\b`, "say again"),
	od("radiocheck", `\bradio check\b|\bhow do you (read|hear)\b`, "radio check"),
	od("ack", `\b(roger|copy|copied|wilco|thanks|thank you|on course|angels \d+)\b`, "roger;copy;wilco"),
}

var (
	reCarrier  = regexp.MustCompile(`(?i)cvn|stennis|forrestal|tarawa|^lha|kuznec|kuznet|1143|invincible|hermes|essex|^cv_`)
	reStraight = regexp.MustCompile(`(?i)tarawa|^lha|invincible|hermes`)
	reRamp     = regexp.MustCompile(`(?i)kuznec|kuznet|1143`)
	reCase     = regexp.MustCompile(`\bcase (1|2|3|one|two|three|free|to|too)\b`)
)

// carrier renvoie le porte-avions ami le plus proche.
func (e *Engine) carrier() *Track {
	o := e.Tr.Own
	var best *Track
	for _, t := range e.Tr.Ships {
		if t.Land || !reCarrier.MatchString(t.Type) || o != nil && o.Side != "" && t.Side != "" && t.Side != o.Side {
			continue
		}
		if best == nil || o != nil && t.Pos.Sub(o.Pos).Len() < best.Pos.Sub(o.Pos).Len() {
			best = t
		}
	}
	if best != nil && o != nil && best.Pos.Sub(o.Pos).Len() > 200*nm {
		return nil
	}
	return best
}

func shipHdg(t *Track) float64 {
	if t.GS > 3 {
		return t.Trk
	}
	return t.Hdg
}

// deckAngle : écart entre la route du bateau et la piste oblique, à gauche.
func deckAngle(t *Track) float64 {
	switch {
	case reStraight.MatchString(t.Type):
		return 0
	case reRamp.MatchString(t.Type):
		return 7
	}
	return 9
}

// astern place un avion par rapport à l'axe d'appontage : distance derrière le
// bateau et écart à droite de l'axe.
func astern(ship *Track, p Vec, hdg float64) (d, c float64) {
	v := p.Sub(ship.Pos)
	return -v.Dot(dirVec(hdg)), v.Dot(dirVec(hdg + 90))
}

// deckWind est le vent sur le pont, en nœuds.
func (e *Engine) deckWind(ship *Track) int {
	v := dirVec(shipHdg(ship)).Mul(ship.GS)
	if e.WindOK {
		v = v.Add(dirVec(e.WindDir + e.F.MagVar).Mul(e.WindKt))
	}
	return int(math.Round(v.Len()))
}

// clock est l'heure de la mission, ou celle du PC si DCS ne la donne pas.
func (e *Engine) clock(t time.Time) time.Time {
	if e.TODAt.IsZero() {
		return t
	}
	return time.Date(2000, 1, 1, 0, 0, int(e.TOD), 0, time.UTC).Add(t.Sub(e.TODAt))
}

func (e *Engine) night() bool {
	if e.TODAt.IsZero() {
		return false
	}
	h := e.clock(e.Now()).Hour()
	return h < 7 || h >= 19
}

// boatOn transfère à une autre position du porte-avions.
func (e *Engine) boatOn(p *Pilot, svc string) string {
	return e.contact(p, e.sideName(svc), e.stationFreqs(svc))
}

func (e *Engine) boat(p *Pilot, in, text string) {
	b, ship, o := &e.CV, e.carrier(), e.Tr.Own
	if o == nil {
		e.say(p, "", "", "negative radar contact, say your position")
		return
	}
	brc := shipHdg(ship)
	fb := brc - deckAngle(ship)
	v := o.Pos.Sub(ship.Pos)
	dist := v.Len()
	if m := reCase.FindStringSubmatch(text); m != nil && in != "ball" {
		c := map[string]int{"1": 1, "one": 1, "2": 2, "two": 2, "to": 2, "too": 2, "3": 3, "three": 3, "free": 3}[m[1]]
		if c != b.Case && b.Phase != cvBall {
			b.Case, b.Phase, in = c, "", "inbound"
		}
	}
	onDeck := dist < 300 && math.Abs(o.GS-ship.GS) < 25
	switch in {
	case "emergency":
		b.Phase = cvCharlie
		e.say(p, "", "", "roger emergency, ready deck, mother bears %s, %s, BRC %s, Charlie on arrival, report the ball", e.mag(ship.Pos.Sub(o.Pos).Hdg()), miles(dist), e.mag(brc))
	case "cancel":
		b.Phase = ""
		e.say(p, "", "", "roger, recovery cancelled, good day")
	case "launch":
		if !onDeck {
			e.say(p, "", "", "negative, you are not on deck")
			return
		}
		b.Phase = cvLaunch
		if p.Svc != svcBoat {
			e.say(p, "", "", "%s", e.boatOn(p, svcBoat))
			return
		}
		e.say(p, "", "", "BRC %s, wind over deck %d knots, follow the directors to the catapult, after launch clearing turn, 500 feet until 7 miles, report airborne", e.mag(brc), e.deckWind(ship))
	case "airborne":
		b.Phase = ""
		e.say(p, "", "", "roger, proceed on mission, %s", e.boatOn(p, svcAwacs))
	case "deck":
		b.Phase = cvDeck
		e.say(p, "", "", "roger, follow the directors")
	case "inbound":
		e.recover(p, ship, dist)
	case "established":
		if b.Phase != cvMarshal {
			e.recover(p, ship, dist)
			return
		}
		e.say(p, "", "", "roger, angels %d, expected approach time %02d", b.Angels, e.clock(b.Push).Minute())
	case "commence":
		if b.Phase != cvMarshal {
			if b.Phase == cvHold {
				e.say(p, "", "", "%s", e.boatOn(p, svcBoat))
				return
			}
			e.recover(p, ship, dist)
			return
		}
		if w := b.Push.Sub(e.Now()); w > 30*time.Second && e.boatTraffic(ship, 45*nm) > 0 {
			e.say(p, "", "", "negative, traffic ahead, hold angels %d, expected approach time %02d", b.Angels, e.clock(b.Push).Minute())
			return
		}
		b.Phase, b.said = cvApproach, 99
		e.say(p, "", "", "roger, radar contact %s, final bearing %s, %s, report platform", miles(dist), e.mag(fb), e.boatOn(p, svcBoatApp))
	case "platform":
		if b.Case < 2 {
			e.recover(p, ship, dist)
			return
		}
		b.Phase, b.said = cvApproach, 99
		d, c := astern(ship, o.Pos, fb)
		e.say(p, "", "", "roger platform, continue descent 1200 feet, fly heading %s", e.mag(onCourse(fb, d, c)))
	case "see10":
		if b.Case == 3 && b.Phase == cvApproach {
			e.say(p, "", "", "roger, continue")
			return
		}
		if b.Case == 2 {
			b.Phase = cvCharlie
		}
		if p.Svc != svcBoat {
			e.say(p, "", "", "roger, %s", e.boatOn(p, svcBoat))
			return
		}
		e.say(p, "", "", "roger, BRC %s, report overhead", e.mag(brc))
	case "overhead":
		if p.Svc != svcBoat {
			e.say(p, "", "", "%s", e.boatOn(p, svcBoat))
			return
		}
		if t := e.boatTraffic(ship, 4*nm); t > 0 {
			b.Phase = cvHold
			e.say(p, "", "", "roger, signal Delta, hold angels %d, %d in the pattern", max(b.Angels, 2), t)
			return
		}
		b.Phase = cvCharlie
		e.say(p, "", "", "roger, BRC %s, signal Charlie, report initial", e.mag(brc))
	case "break":
		b.Phase = cvCharlie
		e.say(p, "", "", "roger, BRC %s, cleared to break, report abeam", e.mag(brc))
	case "abeam":
		b.Phase = cvCharlie
		if b.Case == 3 {
			b.Phase, b.said = cvBolter, 99
		}
		e.say(p, "", "", "roger, report the ball")
	case "ball":
		if b.Phase == cvDeck {
			return
		}
		b.Phase = cvBall
		if reClara.MatchString(text) {
			d, c := astern(ship, o.Pos, fb)
			e.say(p, "", "", "Paddles, roger Clara, %s, %s", deckGlide(o, d), lineup(d, c))
			return
		}
		e.say(p, "", "", "Paddles, roger ball, %d knots", e.deckWind(ship))
	case "bolter":
		e.bolter(p, fb, brc)
	}
}

var reClara = regexp.MustCompile(`\bcl[ea]ra\b`)

// boatTraffic compte les autres avions amis en vol près du bateau.
func (e *Engine) boatTraffic(ship *Track, r float64) (n int) {
	for _, t := range e.Tr.List() {
		if d := t.Pos.Sub(ship.Pos).Len(); d < r && math.Abs(t.GS-ship.GS) > 40 && t.AltFt < 12000 && e.sideOf(t) != "hostile" {
			n++
		}
	}
	return
}

// recover répond à la première demande d'appontage.
func (e *Engine) recover(p *Pilot, ship *Track, dist float64) {
	b, o := &e.CV, e.Tr.Own
	if p.Svc != svcMarshal {
		e.say(p, "", "", "%s", e.boatOn(p, svcMarshal))
		return
	}
	if b.Case == 0 {
		b.Case = e.boatCase()
	}
	brc := shipHdg(ship)
	mother := fmt.Sprintf("mother bears %s, %s", e.mag(ship.Pos.Sub(o.Pos).Hdg()), miles(dist))
	n := min(e.boatTraffic(ship, 45*nm), 6)
	if b.Case == 1 {
		b.Phase, b.Angels = cvHold, 2+min(n, 4)
		e.say(p, "", "", "case one recovery, %s, expected BRC %s, %shold overhead angels %d, report see you at 10", mother, e.mag(brc), e.qnhText(), b.Angels)
		return
	}
	fb := brc - deckAngle(ship)
	b.Phase, b.Angels = cvMarshal, 6+n
	dme := b.Angels + 15
	pt := ship.Pos.Add(dirVec(fb + 180).Mul(float64(dme) * nm))
	eta := time.Duration(pt.Sub(o.Pos).Len()/(280*kt)) * time.Second
	now := e.Now()
	c := e.clock(now)
	b.Push = now.Add(eta + 3*time.Minute + time.Duration(n)*time.Minute)
	b.Push = b.Push.Add(time.Duration(60-e.clock(b.Push).Second()) * time.Second)
	e.say(p, "", "", "case %s recovery, CV-1 approach, final bearing %s, %smarshal on the %s radial, %d miles, angels %d, expected approach time %02d, time now %02d, report established", map[int]string{2: "two", 3: "three"}[b.Case], e.mag(fb), e.qnhText(), e.mag(fb+180), dme, b.Angels, e.clock(b.Push).Minute(), c.Minute())
}

// onCourse donne le cap qui rejoint l'axe final.
func onCourse(fb, d, c float64) float64 {
	return norm360(fb - clamp(math.Atan2(c, math.Max(d, nm))/rad*3, -35, 35))
}

func lineup(d, c float64) string {
	a := math.Atan2(c, math.Max(d, 200)) / rad
	switch {
	case a > 3:
		return "right of course"
	case a > 0.9:
		return "slightly right of course"
	case a < -3:
		return "left of course"
	case a < -0.9:
		return "slightly left of course"
	}
	return "on course"
}

// deckGlide compare l'altitude à un plan de 3,5 degrés, pont à 20 mètres.
func deckGlide(o *Track, d float64) string {
	want := (math.Tan(3.5*rad)*d + 20) / ft
	switch x, tol := o.AltFt-want, 40+d/nm*50; {
	case x > 2*tol:
		return "well above glide path"
	case x > tol:
		return "above glide path"
	case x < -2*tol:
		return "well below glide path"
	case x < -tol:
		return "below glide path"
	}
	return "on glide path"
}

func (e *Engine) bolter(p *Pilot, fb, brc float64) {
	b := &e.CV
	if b.Case == 3 {
		b.Phase, b.said = cvBolter, 99
		delete(p.told, "crosswind")
		e.say(p, "", "", "bolter, climb 1200 feet, fly heading %s", e.mag(brc))
		return
	}
	b.Phase = cvCharlie
	b.pass = Pass{}
	e.say(p, "", "", "bolter, climb 600 feet, turn downwind when clear, report abeam")
}

// boatWatch guide l'approche et suit l'appontage.
func (e *Engine) boatWatch(p *Pilot, quiet bool) {
	b, ship, o := &e.CV, e.carrier(), e.Tr.Own
	if ship == nil || b.Phase == "" || b.Phase == cvLaunch || b.Phase == cvDeck {
		return
	}
	brc := shipHdg(ship)
	fb := brc - deckAngle(ship)
	d, c := astern(ship, o.Pos, fb)
	dist := o.Pos.Sub(ship.Pos).Len()
	if dist < 250 && math.Abs(o.GS-ship.GS) < 12 && o.GS < 60 {
		b.Phase = cvDeck
		p.Svc = svcBoat
		e.say(p, "", "", "good trap, %sfollow the directors", b.pass.grade())
		e.Traps = append(e.Traps, trap{Ship: ship.Type, LSO: b.pass.mark(), Case: b.Case, Night: e.night()})
		b.pass = Pass{}
		return
	}
	if b.Phase == cvBall && d < -350 && o.GS > 80 {
		e.bolter(p, fb, brc)
		return
	}
	b.pass.sample(o, d, c, e.Now())
	in := d > 0 && math.Abs(c) < 0.15*nm+0.1*d && math.Abs(angDiff(o.Trk, fb)) < 25
	switch b.Phase {
	case cvHold:
		if quiet && p.Svc == svcMarshal && dist < 9*nm && e.once(p, "see10", 3*time.Minute) {
			e.say(p, "", "", "10 miles, %s", e.boatOn(p, svcBoat))
		}
	case cvCharlie:
		if quiet && in && d < 0.9*nm && d > 0.25*nm && e.once(p, "ball", 40*time.Second) {
			e.say(p, "", "", "Paddles, call the ball")
		}
	case cvBolter: // Case III : vent arrière, puis nouvelle approche
		switch {
		case !quiet:
		case d < -2*nm && e.once(p, "crosswind", 6*time.Minute):
			e.say(p, "", "", "turn left heading %s, 1200 feet", e.mag(fb+180))
		case d > 6*nm && e.once(p, "retour", 2*time.Minute):
			b.Phase, b.said = cvApproach, 99
			e.say(p, "", "", "turn left heading %s", e.mag(onCourse(fb, d, c)))
		}
	case cvApproach:
		n := int(math.Ceil(d/nm - 0.05))
		if b.Case == 2 {
			if quiet && dist < 10*nm && e.once(p, "see10", 3*time.Minute) {
				b.Phase = cvCharlie
				e.say(p, "", "", "10 miles, level 800 feet, %s when you have the ship in sight", e.boatOn(p, svcBoat))
			}
			return
		}
		if d <= 0 || d > 14*nm {
			return
		}
		if d < 0.9*nm {
			if in && b.said > 0 {
				b.said = 0
				e.say(p, "", "", "three quarter mile, %s, call the ball", lineup(d, c))
			}
			return
		}
		if n >= b.said || n > 10 || e.Now().Sub(p.lastAt) < 6*time.Second || n == 9 || n == 7 {
			return
		}
		b.said = n
		s := fmt.Sprintf("%s, %s, fly heading %s", miles(d), lineup(d, c), e.mag(onCourse(fb, d, c)))
		switch {
		case n == 10:
			s += ", level 1200 feet, dirty up"
		case n == 3:
			s += ", approaching glide path, begin descent"
		case n < 3:
			s += ", " + deckGlide(o, d)
		}
		e.say(p, "", "", "%s", s)
	}
}
