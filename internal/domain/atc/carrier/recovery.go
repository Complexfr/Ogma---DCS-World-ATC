package carrier

import (
	"fmt"
	"math"

	"ogma/internal/config"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// recovery is an aircraft and the ship it talks to, at one moment.
type recovery struct {
	*Carrier
	p       *model.Pilot
	b       *model.Boat
	ship, o *traffic.Track
	brc, fb float64 // course of the ship and final bearing
	dist    float64
	text    string // what the pilot said, if they called
}

func newRecovery(e *Carrier, p *model.Pilot, ship, o *traffic.Track) *recovery {
	brc := ShipHdg(ship)
	return &recovery{Carrier: e, p: p, b: &e.CV, ship: ship, o: o, brc: brc, fb: brc - deckAngle(ship), dist: o.Pos.Sub(ship.Pos).Len()}
}

func (r *recovery) astern() (d, c float64) { return Astern(r.ship, r.o.Pos, r.fb) }

// trapped says goodbye to the aircraft stopped on the deck, and notes its landing.
func (r *recovery) trapped() {
	b := r.b
	b.Phase = CvDeck
	r.p.Svc = station.Boat
	r.Say(r.p, "", "", "good trap, %sfollow the directors", b.Pass.Grade())
	r.Traps = append(r.Traps, Trap{Ship: r.ship.Type, LSO: b.Pass.Mark(), Case: b.Case, Night: r.Night()})
	b.Pass = model.Pass{}
}

// guide says what the aircraft must do next. quiet: nobody is talking.
func (r *recovery) guide(quiet bool) {
	d, c := r.astern()
	switch r.b.Phase {
	case CvHold:
		if quiet && r.p.Svc == station.Marshal && r.dist < config.Carrier.SeeMe && r.Once(r.p, "see10", config.Carrier.SeeMeEvery) {
			r.Say(r.p, "", "", "10 miles, %s", r.BoatOn(r.p, station.Boat))
		}
	case CvCharlie:
		if quiet {
			r.askBall(d, c)
		}
	case CvBolter:
		if quiet {
			r.backToApproach(d, c)
		}
	case CvApproach:
		if r.b.Case == 2 {
			r.toVisual(quiet)
		} else {
			r.talkdown(d, c)
		}
	}
}

// askBall asks for the ball on a short visual final.
func (r *recovery) askBall(d, c float64) {
	if r.inGroove(d, c) && d < config.Carrier.BallFrom && d > config.Carrier.BallTo && r.Once(r.p, "ball", config.Carrier.BallEvery) {
		r.Say(r.p, "", "", "Paddles, call the ball")
	}
}

// inGroove says whether the aircraft is on the final bearing and flies along it.
func (r *recovery) inGroove(d, c float64) bool {
	return d > 0 && math.Abs(c) < config.Carrier.GrooveWidth+0.1*d && math.Abs(geo.AngDiff(r.o.Trk, r.fb)) < 25
}

// backToApproach guides a Case III bolter: downwind, then a new approach.
func (r *recovery) backToApproach(d, c float64) {
	switch {
	case d < config.Carrier.BolterTurn && r.Once(r.p, "crosswind", config.Carrier.BolterEvery):
		r.Say(r.p, "", "", "turn left heading %s, 1200 feet", r.Mag(r.fb+180))
	case d > config.Carrier.BolterBack && r.Once(r.p, "retour", config.Carrier.BolterBackEvery):
		r.b.Phase, r.b.Said = CvApproach, 99
		r.Say(r.p, "", "", "turn left heading %s", r.Mag(onCourse(r.fb, d, c)))
	}
}

// toVisual sends a Case II approach to the visual pattern at ten miles.
func (r *recovery) toVisual(quiet bool) {
	if quiet && r.dist < config.Carrier.VisualAt && r.Once(r.p, "see10", config.Carrier.SeeMeEvery) {
		r.b.Phase = CvCharlie
		r.Say(r.p, "", "", "10 miles, level 800 feet, %s when you have the ship in sight", r.BoatOn(r.p, station.Boat))
	}
}

// talkdown guides a Case III approach mile by mile, down to three quarters of a mile.
func (r *recovery) talkdown(d, c float64) {
	if d <= 0 || d > config.Carrier.TalkdownFrom {
		return
	}
	if d < config.Carrier.BallFrom {
		if r.inGroove(d, c) && r.b.Said > 0 {
			r.b.Said = 0
			r.Say(r.p, "", "", "three quarter mile, %s, call the ball", lineup(d, c))
		}
		return
	}
	n := int(math.Ceil(d/geo.Nm - 0.05))
	if n >= r.b.Said || n > 10 || r.Now().Sub(r.p.LastAt) < config.Carrier.TalkdownQuiet || n == 9 || n == 7 {
		return
	}
	r.b.Said = n
	s := fmt.Sprintf("%s, %s, fly heading %s", phrase.Miles(d), lineup(d, c), r.Mag(onCourse(r.fb, d, c)))
	switch {
	case n == 10:
		s += ", level 1200 feet, dirty up"
	case n == 3:
		s += ", approaching glide path, begin descent"
	case n < 3:
		s += ", " + deckGlide(r.o, d)
	}
	r.Say(r.p, "", "", "%s", s)
}
