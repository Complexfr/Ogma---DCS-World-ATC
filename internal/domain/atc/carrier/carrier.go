// Package carrier is the ship: marshal, approach, landing signal officer.
package carrier

import (
	"fmt"
	"math"
	"regexp"
	"time"

	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// Carrier runs the approaches to the ship.
type Carrier struct {
	*desk.Desk

	Traps []Trap // traps to enter in the logbook
}

// Carrier: Case I visual, Case II (hold behind the ship, then visual pattern),
// Case III at night or in bad weather, guided down to three quarters of a mile.
// Reference: DCS Supercarrier guide.

const (
	CvHold     = "hold"     // Case I: holding overhead
	CvCharlie  = "charlie"  // Case I: cleared into the pattern
	CvMarshal  = "marshal"  // Case II and III: holding behind the ship
	CvApproach = "approach" // descent and guidance
	CvBall     = "ball"
	CvBolter   = "bolter"
	CvDeck     = "deck"
	CvLaunch   = "launch"
)

var (
	reStraight = regexp.MustCompile(`(?i)tarawa|^lha|invincible|hermes`)
	reRamp     = regexp.MustCompile(`(?i)kuznec|kuznet|1143`)
	reCase     = regexp.MustCompile(`\bcase (1|2|3|one|two|three|free|to|too)\b`)
)

func ShipHdg(t *traffic.Track) float64 {
	if t.GS > 3 {
		return t.Trk
	}
	return t.Hdg
}

// deckAngle: angle between the ship's course and the angled deck, to the left.
func deckAngle(t *traffic.Track) float64 {
	switch {
	case reStraight.MatchString(t.Type):
		return 0
	case reRamp.MatchString(t.Type):
		return 7
	}
	return 9
}

// Astern places an aircraft relative to the landing centreline: distance behind
// the ship and offset to the right of the centreline.
func Astern(ship *traffic.Track, p geo.Vec, hdg float64) (d, c float64) {
	v := p.Sub(ship.Pos)
	return -v.Dot(geo.DirVec(hdg)), v.Dot(geo.DirVec(hdg + 90))
}

// deckWind is the wind over the deck, in knots.
func (e *Carrier) deckWind(ship *traffic.Track) int {
	v := geo.DirVec(ShipHdg(ship)).Mul(ship.GS)
	if e.WindOK {
		v = v.Add(geo.DirVec(e.WindDir + e.F.MagVar).Mul(e.WindKt))
	}
	return int(math.Round(v.Len()))
}

// BoatOn hands off to another carrier position.
func (e *Carrier) BoatOn(p *model.Pilot, svc string) string {
	return e.Contact(p, e.SideName(svc), e.StationFreqs(svc))
}

func (e *Carrier) Boat(p *model.Pilot, in, text string) {
	b, ship, o := &e.CV, e.Ship(), e.Tr.Own
	if o == nil {
		e.Say(p, "", "", "negative radar contact, say your position")
		return
	}
	brc := ShipHdg(ship)
	fb := brc - deckAngle(ship)
	v := o.Pos.Sub(ship.Pos)
	dist := v.Len()
	if m := reCase.FindStringSubmatch(text); m != nil && in != "ball" {
		c := map[string]int{"1": 1, "one": 1, "2": 2, "two": 2, "to": 2, "too": 2, "3": 3, "three": 3, "free": 3}[m[1]]
		if c != b.Case && b.Phase != CvBall {
			b.Case, b.Phase, in = c, "", "inbound"
		}
	}
	onDeck := dist < 300 && math.Abs(o.GS-ship.GS) < 25
	switch in {
	case "emergency":
		b.Phase = CvCharlie
		e.Say(p, "", "", "roger emergency, ready deck, mother bears %s, %s, BRC %s, Charlie on arrival, report the ball", e.Mag(ship.Pos.Sub(o.Pos).Hdg()), phrase.Miles(dist), e.Mag(brc))
	case "cancel":
		b.Phase = ""
		e.Say(p, "", "", "roger, recovery cancelled, good day")
	case "launch":
		if !onDeck {
			e.Say(p, "", "", "negative, you are not on deck")
			return
		}
		b.Phase = CvLaunch
		if p.Svc != station.Boat {
			e.Say(p, "", "", "%s", e.BoatOn(p, station.Boat))
			return
		}
		e.Say(p, "", "", "BRC %s, wind over deck %d knots, follow the directors to the catapult, after launch clearing turn, 500 feet until 7 miles, report airborne", e.Mag(brc), e.deckWind(ship))
	case "airborne":
		b.Phase = ""
		e.Say(p, "", "", "roger, proceed on mission, %s", e.BoatOn(p, station.Awacs))
	case "deck":
		b.Phase = CvDeck
		e.Say(p, "", "", "roger, follow the directors")
	case "inbound":
		e.recover(p, ship, dist)
	case "established":
		if b.Phase != CvMarshal {
			e.recover(p, ship, dist)
			return
		}
		e.Say(p, "", "", "roger, angels %d, expected approach time %02d", b.Angels, e.Clock(b.Push).Minute())
	case "commence":
		if b.Phase != CvMarshal {
			if b.Phase == CvHold {
				e.Say(p, "", "", "%s", e.BoatOn(p, station.Boat))
				return
			}
			e.recover(p, ship, dist)
			return
		}
		if w := b.Push.Sub(e.Now()); w > 30*time.Second && e.boatTraffic(ship, 45*geo.Nm) > 0 {
			e.Say(p, "", "", "negative, traffic ahead, hold angels %d, expected approach time %02d", b.Angels, e.Clock(b.Push).Minute())
			return
		}
		b.Phase, b.Said = CvApproach, 99
		e.Say(p, "", "", "roger, radar contact %s, final bearing %s, %s, report platform", phrase.Miles(dist), e.Mag(fb), e.BoatOn(p, station.BoatApp))
	case "platform":
		if b.Case < 2 {
			e.recover(p, ship, dist)
			return
		}
		b.Phase, b.Said = CvApproach, 99
		d, c := Astern(ship, o.Pos, fb)
		e.Say(p, "", "", "roger platform, continue descent 1200 feet, fly heading %s", e.Mag(onCourse(fb, d, c)))
	case "see10":
		if b.Case == 3 && b.Phase == CvApproach {
			e.Say(p, "", "", "roger, continue")
			return
		}
		if b.Case == 2 {
			b.Phase = CvCharlie
		}
		if p.Svc != station.Boat {
			e.Say(p, "", "", "roger, %s", e.BoatOn(p, station.Boat))
			return
		}
		e.Say(p, "", "", "roger, BRC %s, report overhead", e.Mag(brc))
	case "overhead":
		if p.Svc != station.Boat {
			e.Say(p, "", "", "%s", e.BoatOn(p, station.Boat))
			return
		}
		if t := e.boatTraffic(ship, 4*geo.Nm); t > 0 {
			b.Phase = CvHold
			e.Say(p, "", "", "roger, signal Delta, hold angels %d, %d in the pattern", max(b.Angels, 2), t)
			return
		}
		b.Phase = CvCharlie
		e.Say(p, "", "", "roger, BRC %s, signal Charlie, report initial", e.Mag(brc))
	case "break":
		b.Phase = CvCharlie
		e.Say(p, "", "", "roger, BRC %s, cleared to break, report abeam", e.Mag(brc))
	case "abeam":
		b.Phase = CvCharlie
		if b.Case == 3 {
			b.Phase, b.Said = CvBolter, 99
		}
		e.Say(p, "", "", "roger, report the ball")
	case "ball":
		if b.Phase == CvDeck {
			return
		}
		b.Phase = CvBall
		if reClara.MatchString(text) {
			d, c := Astern(ship, o.Pos, fb)
			e.Say(p, "", "", "Paddles, roger Clara, %s, %s", deckGlide(o, d), lineup(d, c))
			return
		}
		e.Say(p, "", "", "Paddles, roger ball, %d knots", e.deckWind(ship))
	case "bolter":
		e.bolter(p, fb, brc)
	}
}

var reClara = regexp.MustCompile(`\bcl[ea]ra\b`)

// boatTraffic counts the other friendly aircraft flying near the ship.
func (e *Carrier) boatTraffic(ship *traffic.Track, r float64) (n int) {
	for _, t := range e.Tr.List() {
		if d := t.Pos.Sub(ship.Pos).Len(); d < r && math.Abs(t.GS-ship.GS) > 40 && t.AltFt < 12000 && e.SideOf(t) != "hostile" {
			n++
		}
	}
	return
}

// recover answers the first carrier landing request.
func (e *Carrier) recover(p *model.Pilot, ship *traffic.Track, dist float64) {
	b, o := &e.CV, e.Tr.Own
	if p.Svc != station.Marshal {
		e.Say(p, "", "", "%s", e.BoatOn(p, station.Marshal))
		return
	}
	if b.Case == 0 {
		b.Case = e.BoatCase()
	}
	brc := ShipHdg(ship)
	mother := fmt.Sprintf("mother bears %s, %s", e.Mag(ship.Pos.Sub(o.Pos).Hdg()), phrase.Miles(dist))
	n := min(e.boatTraffic(ship, 45*geo.Nm), 6)
	if b.Case == 1 {
		b.Phase, b.Angels = CvHold, 2+min(n, 4)
		e.Say(p, "", "", "case one recovery, %s, expected BRC %s, %shold overhead angels %d, report see you at 10", mother, e.Mag(brc), e.QnhText(), b.Angels)
		return
	}
	fb := brc - deckAngle(ship)
	b.Phase, b.Angels = CvMarshal, 6+n
	dme := b.Angels + 15
	pt := ship.Pos.Add(geo.DirVec(fb + 180).Mul(float64(dme) * geo.Nm))
	eta := time.Duration(pt.Sub(o.Pos).Len()/(280*geo.Kt)) * time.Second
	now := e.Now()
	c := e.Clock(now)
	b.Push = now.Add(eta + 3*time.Minute + time.Duration(n)*time.Minute)
	b.Push = b.Push.Add(time.Duration(60-e.Clock(b.Push).Second()) * time.Second)
	e.Say(p, "", "", "case %s recovery, CV-1 approach, final bearing %s, %smarshal on the %s radial, %d miles, angels %d, expected approach time %02d, time now %02d, report established", map[int]string{2: "two", 3: "three"}[b.Case], e.Mag(fb), e.QnhText(), e.Mag(fb+180), dme, b.Angels, e.Clock(b.Push).Minute(), c.Minute())
}

// onCourse gives the heading that joins the final bearing.
func onCourse(fb, d, c float64) float64 {
	return geo.Norm360(fb - geo.Clamp(math.Atan2(c, math.Max(d, geo.Nm))/geo.Rad*3, -35, 35))
}

func lineup(d, c float64) string {
	a := math.Atan2(c, math.Max(d, 200)) / geo.Rad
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

// deckGlide compares the altitude with a 3.5 degree glide path, deck at 20 metres.
func deckGlide(o *traffic.Track, d float64) string {
	want := (math.Tan(3.5*geo.Rad)*d + 20) / geo.Ft
	switch x, tol := o.AltFt-want, 40+d/geo.Nm*50; {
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

func (e *Carrier) bolter(p *model.Pilot, fb, brc float64) {
	b := &e.CV
	if b.Case == 3 {
		b.Phase, b.Said = CvBolter, 99
		delete(p.Told, "crosswind")
		e.Say(p, "", "", "bolter, climb 1200 feet, fly heading %s", e.Mag(brc))
		return
	}
	b.Phase = CvCharlie
	b.Pass = model.Pass{}
	e.Say(p, "", "", "bolter, climb 600 feet, turn downwind when clear, report abeam")
}

// boatWatch guides the approach and follows the carrier landing.
func (e *Carrier) BoatWatch(p *model.Pilot, quiet bool) {
	b, ship, o := &e.CV, e.Ship(), e.Tr.Own
	if ship == nil || b.Phase == "" || b.Phase == CvLaunch || b.Phase == CvDeck {
		return
	}
	brc := ShipHdg(ship)
	fb := brc - deckAngle(ship)
	d, c := Astern(ship, o.Pos, fb)
	dist := o.Pos.Sub(ship.Pos).Len()
	if dist < 250 && math.Abs(o.GS-ship.GS) < 12 && o.GS < 60 {
		b.Phase = CvDeck
		p.Svc = station.Boat
		e.Say(p, "", "", "good trap, %sfollow the directors", b.Pass.Grade())
		e.Traps = append(e.Traps, Trap{Ship: ship.Type, LSO: b.Pass.Mark(), Case: b.Case, Night: e.Night()})
		b.Pass = model.Pass{}
		return
	}
	if b.Phase == CvBall && d < -350 && o.GS > 80 {
		e.bolter(p, fb, brc)
		return
	}
	b.Pass.Sample(o, d, c, e.Now())
	in := d > 0 && math.Abs(c) < 0.15*geo.Nm+0.1*d && math.Abs(geo.AngDiff(o.Trk, fb)) < 25
	switch b.Phase {
	case CvHold:
		if quiet && p.Svc == station.Marshal && dist < 9*geo.Nm && e.Once(p, "see10", 3*time.Minute) {
			e.Say(p, "", "", "10 miles, %s", e.BoatOn(p, station.Boat))
		}
	case CvCharlie:
		if quiet && in && d < 0.9*geo.Nm && d > 0.25*geo.Nm && e.Once(p, "ball", 40*time.Second) {
			e.Say(p, "", "", "Paddles, call the ball")
		}
	case CvBolter: // Case III: downwind, then a new approach
		switch {
		case !quiet:
		case d < -2*geo.Nm && e.Once(p, "crosswind", 6*time.Minute):
			e.Say(p, "", "", "turn left heading %s, 1200 feet", e.Mag(fb+180))
		case d > 6*geo.Nm && e.Once(p, "retour", 2*time.Minute):
			b.Phase, b.Said = CvApproach, 99
			e.Say(p, "", "", "turn left heading %s", e.Mag(onCourse(fb, d, c)))
		}
	case CvApproach:
		n := int(math.Ceil(d/geo.Nm - 0.05))
		if b.Case == 2 {
			if quiet && dist < 10*geo.Nm && e.Once(p, "see10", 3*time.Minute) {
				b.Phase = CvCharlie
				e.Say(p, "", "", "10 miles, level 800 feet, %s when you have the ship in sight", e.BoatOn(p, station.Boat))
			}
			return
		}
		if d <= 0 || d > 14*geo.Nm {
			return
		}
		if d < 0.9*geo.Nm {
			if in && b.Said > 0 {
				b.Said = 0
				e.Say(p, "", "", "three quarter mile, %s, call the ball", lineup(d, c))
			}
			return
		}
		if n >= b.Said || n > 10 || e.Now().Sub(p.LastAt) < 6*time.Second || n == 9 || n == 7 {
			return
		}
		b.Said = n
		s := fmt.Sprintf("%s, %s, fly heading %s", phrase.Miles(d), lineup(d, c), e.Mag(onCourse(fb, d, c)))
		switch {
		case n == 10:
			s += ", level 1200 feet, dirty up"
		case n == 3:
			s += ", approaching glide path, begin descent"
		case n < 3:
			s += ", " + deckGlide(o, d)
		}
		e.Say(p, "", "", "%s", s)
	}
}

// Trap is a carrier landing, left by the carrier's ATC.
type Trap struct {
	Ship  string
	LSO   string
	Case  int
	Night bool
}
