// Package carrier is the ship: marshal, approach, landing signal officer.
package carrier

import (
	"fmt"
	"math"
	"regexp"
	"time"

	"ogma/internal/config"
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

// Boat answers a call to the ship.
func (e *Carrier) Boat(p *model.Pilot, in, text string) {
	ship, o := e.Ship(), e.Tr.Own
	if o == nil {
		e.Say(p, "", "", "negative radar contact, say your position")
		return
	}
	r := newRecovery(e, p, ship, o)
	r.text = text
	if in != "ball" && r.newCase() {
		in = "inbound"
	}
	if answer := answers[in]; answer != nil {
		answer(r)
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
	n := min(e.boatTraffic(ship, config.Carrier.ControlArea), 6)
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
	b.Push = now.Add(eta + config.Carrier.PushMargin + time.Duration(n)*time.Minute)
	b.Push = b.Push.Add(time.Duration(60-e.Clock(b.Push).Second()) * time.Second)
	e.Say(p, "", "", "case %s recovery, CV-1 approach, final bearing %s, %smarshal on the %s radial, %d miles, angels %d, expected approach time %02d, time now %02d, report established", map[int]string{2: "two", 3: "three"}[b.Case], e.Mag(fb), e.QnhText(), e.Mag(fb+180), dme, b.Angels, e.Clock(b.Push).Minute(), c.Minute())
}

// onCourse gives the heading that joins the final bearing.
func onCourse(fb, d, c float64) float64 {
	return geo.Norm360(fb - geo.Clamp(math.Atan2(c, math.Max(d, config.Carrier.NearestAim))/geo.Rad*3, -35, 35))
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
	want := (math.Tan(config.Carrier.Glide*geo.Rad)*d + 20) / geo.Ft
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

// BoatWatch guides the approach and follows the carrier landing.
func (e *Carrier) BoatWatch(p *model.Pilot, quiet bool) {
	b, ship, o := &e.CV, e.Ship(), e.Tr.Own
	if ship == nil || b.Phase == "" || b.Phase == CvLaunch || b.Phase == CvDeck {
		return
	}
	r := newRecovery(e, p, ship, o)
	if r.dist < 250 && math.Abs(o.GS-ship.GS) < 12 && o.GS < 60 {
		r.trapped()
		return
	}
	d, c := r.astern()
	if b.Phase == CvBall && d < -350 && o.GS > 80 {
		e.bolter(p, r.fb, r.brc)
		return
	}
	b.Pass.Sample(o, d, c, e.Now())
	r.guide(quiet)
}

// Trap is a carrier landing, left by the carrier's ATC.
type Trap struct {
	Ship  string
	LSO   string
	Case  int
	Night bool
}
