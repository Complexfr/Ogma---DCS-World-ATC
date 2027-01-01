package carrier

import (
	"math"

	"ogma/internal/config"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
)

// answers gives the reply of the ship to each call of the pilot.
var answers = map[string]func(*recovery){
	"emergency":   (*recovery).emergency,
	"cancel":      (*recovery).cancel,
	"launch":      (*recovery).launch,
	"airborne":    (*recovery).airborne,
	"deck":        (*recovery).deck,
	"inbound":     (*recovery).inbound,
	"established": (*recovery).established,
	"commence":    (*recovery).commence,
	"platform":    (*recovery).platform,
	"see10":       (*recovery).see10,
	"overhead":    (*recovery).overhead,
	"break":       (*recovery).cleared,
	"abeam":       (*recovery).abeam,
	"ball":        (*recovery).ball,
	"bolter":      (*recovery).bolted,
}

// newCase starts the recovery again if the pilot names another case.
func (r *recovery) newCase() bool {
	m := reCase.FindStringSubmatch(r.text)
	if m == nil {
		return false
	}
	c := map[string]int{"1": 1, "one": 1, "2": 2, "two": 2, "to": 2, "too": 2, "3": 3, "three": 3, "free": 3}[m[1]]
	if c == r.b.Case || r.b.Phase == CvBall {
		return false
	}
	r.b.Case, r.b.Phase = c, ""
	return true
}

func (r *recovery) emergency() {
	r.b.Phase = CvCharlie
	r.Say(r.p, "", "", "roger emergency, ready deck, mother bears %s, %s, BRC %s, Charlie on arrival, report the ball", r.Mag(r.ship.Pos.Sub(r.o.Pos).Hdg()), phrase.Miles(r.dist), r.Mag(r.brc))
}

func (r *recovery) cancel() {
	r.b.Phase = ""
	r.Say(r.p, "", "", "roger, recovery cancelled, good day")
}

func (r *recovery) launch() {
	if onDeck := r.dist < 300 && math.Abs(r.o.GS-r.ship.GS) < 25; !onDeck {
		r.Say(r.p, "", "", "negative, you are not on deck")
		return
	}
	r.b.Phase = CvLaunch
	if r.p.Svc != station.Boat {
		r.Say(r.p, "", "", "%s", r.BoatOn(r.p, station.Boat))
		return
	}
	r.Say(r.p, "", "", "BRC %s, wind over deck %d knots, follow the directors to the catapult, after launch clearing turn, 500 feet until 7 miles, report airborne", r.Mag(r.brc), r.deckWind(r.ship))
}

func (r *recovery) airborne() {
	r.b.Phase = ""
	r.Say(r.p, "", "", "roger, proceed on mission, %s", r.BoatOn(r.p, station.Awacs))
}

func (r *recovery) deck() {
	r.b.Phase = CvDeck
	r.Say(r.p, "", "", "roger, follow the directors")
}

func (r *recovery) inbound() { r.recover(r.p, r.ship, r.dist) }

func (r *recovery) established() {
	if r.b.Phase != CvMarshal {
		r.inbound()
		return
	}
	r.Say(r.p, "", "", "roger, angels %d, expected approach time %02d", r.b.Angels, r.Clock(r.b.Push).Minute())
}

// commence starts the descent from the marshal, if nobody is ahead.
func (r *recovery) commence() {
	b := r.b
	switch b.Phase {
	case CvMarshal:
	case CvHold:
		r.Say(r.p, "", "", "%s", r.BoatOn(r.p, station.Boat))
		return
	default:
		r.inbound()
		return
	}
	if w := b.Push.Sub(r.Now()); w > config.Carrier.PushWait && r.boatTraffic(r.ship, config.Carrier.ControlArea) > 0 {
		r.Say(r.p, "", "", "negative, traffic ahead, hold angels %d, expected approach time %02d", b.Angels, r.Clock(b.Push).Minute())
		return
	}
	b.Phase, b.Said = CvApproach, 99
	r.Say(r.p, "", "", "roger, radar contact %s, final bearing %s, %s, report platform", phrase.Miles(r.dist), r.Mag(r.fb), r.BoatOn(r.p, station.BoatApp))
}

func (r *recovery) platform() {
	if r.b.Case < 2 {
		r.inbound()
		return
	}
	r.b.Phase, r.b.Said = CvApproach, 99
	d, c := r.astern()
	r.Say(r.p, "", "", "roger platform, continue descent 1200 feet, fly heading %s", r.Mag(onCourse(r.fb, d, c)))
}

func (r *recovery) see10() {
	if r.b.Case == 3 && r.b.Phase == CvApproach {
		r.Say(r.p, "", "", "roger, continue")
		return
	}
	if r.b.Case == 2 {
		r.b.Phase = CvCharlie
	}
	if r.p.Svc != station.Boat {
		r.Say(r.p, "", "", "roger, %s", r.BoatOn(r.p, station.Boat))
		return
	}
	r.Say(r.p, "", "", "roger, BRC %s, report overhead", r.Mag(r.brc))
}

func (r *recovery) overhead() {
	if r.p.Svc != station.Boat {
		r.Say(r.p, "", "", "%s", r.BoatOn(r.p, station.Boat))
		return
	}
	if t := r.boatTraffic(r.ship, config.Carrier.Pattern); t > 0 {
		r.b.Phase = CvHold
		r.Say(r.p, "", "", "roger, signal Delta, hold angels %d, %d in the pattern", max(r.b.Angels, 2), t)
		return
	}
	r.b.Phase = CvCharlie
	r.Say(r.p, "", "", "roger, BRC %s, signal Charlie, report initial", r.Mag(r.brc))
}

// cleared answers the call at the break.
func (r *recovery) cleared() {
	r.b.Phase = CvCharlie
	r.Say(r.p, "", "", "roger, BRC %s, cleared to break, report abeam", r.Mag(r.brc))
}

func (r *recovery) abeam() {
	r.b.Phase = CvCharlie
	if r.b.Case == 3 {
		r.b.Phase, r.b.Said = CvBolter, 99
	}
	r.Say(r.p, "", "", "roger, report the ball")
}

func (r *recovery) ball() {
	if r.b.Phase == CvDeck {
		return
	}
	r.b.Phase = CvBall
	if reClara.MatchString(r.text) {
		d, c := r.astern()
		r.Say(r.p, "", "", "Paddles, roger Clara, %s, %s", deckGlide(r.o, d), lineup(d, c))
		return
	}
	r.Say(r.p, "", "", "Paddles, roger ball, %d knots", r.deckWind(r.ship))
}

func (r *recovery) bolted() { r.bolter(r.p, r.fb, r.brc) }
