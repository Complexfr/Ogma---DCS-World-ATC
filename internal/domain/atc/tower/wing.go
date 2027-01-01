package tower

import (
	"fmt"
	"math"

	"ogma/internal/config"
	"ogma/internal/domain/aircraft"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/traffic"
)

// Wing follows the wingmen and the tanker.
type Wing struct {
	*desk.Desk
}

// Split separates the flight for individual approaches.
func (e *Wing) Split(p *model.Pilot, o *traffic.Track) {
	switch {
	case p.Flight < 2:
		e.Say(p, "", "", "I have you as a single ship, say number in flight")
	case o != nil && o.Ground:
		e.Say(p, "", "", "roger, taxi individually, wingmen follow the leader")
	default:
		n := p.Flight
		p.Split = true
		e.Say(p, "", "", "flight split approved, lead number 1, wingm%sn 2 miles in trail, 500 feet above until established, %d individual landings, lead continue", map[bool]string{true: "a", false: "e"}[n == 2], n)
	}
}

// ---- Refuelling ----------------------------------------------------------------

// tanker finds the nearest friendly tanker.
func (e *Wing) tanker(id string) *traffic.Track {
	o := e.Tr.Own
	if o == nil {
		return nil
	}
	for _, t := range e.Tr.List() { // only the first one counts without an identifier
		if id != "" && t.ID != id {
			continue
		}
		if s := e.SideOf(t); !t.Ground && t.GS > config.Tracks.Flying && aircraft.Of(t.Type).Tanker && s != "hostile" && s != "neutral" {
			if id != "" {
				return t
			}
			best := t
			for _, x := range e.Tr.List() {
				if y := e.SideOf(x); !x.Ground && x.GS > config.Tracks.Flying && aircraft.Of(x.Type).Tanker && y != "hostile" && y != "neutral" && x.Pos.Sub(o.Pos).Len() < best.Pos.Sub(o.Pos).Len() {
					best = x
				}
			}
			return best
		}
	}
	return nil
}

// Cutoff is the heading that intercepts a moving aircraft at your current speed.
func Cutoff(o, t *traffic.Track) float64 {
	v := t.Pos.Sub(o.Pos)
	spd := math.Max(o.GS, 250) * geo.Kt
	at := v
	for i := 0; i < 6; i++ {
		at = v.Add(geo.DirVec(t.Trk).Mul(t.GS * geo.Kt * at.Len() / spd))
	}
	if at.Len() > 3*v.Len() {
		return v.Hdg() // tail chase: leading makes no sense
	}
	return at.Hdg()
}

func (e *Wing) tankerText(o, t *traffic.Track) string {
	v := t.Pos.Sub(o.Pos)
	return fmt.Sprintf("tanker bears %s, %s, %s, tracking %s, %d knots", e.Mag(v.Hdg()), phrase.Miles(v.Len()), model.Thousands(t.AltFt), phrase.Cardinal(t.Trk), phrase.Round(t.GS, 10))
}

// Join starts the rendezvous with the tanker.
func (e *Wing) Join(p *model.Pilot) {
	o, t := e.Tr.Own, e.tanker("")
	if t == nil {
		e.Say(p, "", "", "no tanker on station")
		return
	}
	p.Tank, p.TankAt, p.TankNear = t.ID, e.Now(), false
	h := Cutoff(o, t)
	p.VecHdg = h
	e.Say(p, "", "", "%s, steer %s, approach 1000 feet below", e.tankerText(o, t), e.Mag(h))
}

// JoinWatch corrects the heading and warns before arrival. The DCS tanker keeps
// its own radio: only it clears you for contact.
func (e *Wing) JoinWatch(p *model.Pilot, quiet bool) bool {
	if p.Tank == "" {
		return false
	}
	o, t := e.Tr.Own, e.tanker(p.Tank)
	if t == nil {
		if quiet && e.Now().Sub(p.TankAt) > config.Tanker.Every {
			p.Tank = ""
			e.Say(p, "", "", "tanker contact lost, say intentions")
		}
		return false
	}
	d := t.Pos.Sub(o.Pos).Len()
	since := e.Now().Sub(p.TankAt)
	switch {
	case !quiet:
	case d < config.Tanker.Contact && math.Abs(t.AltFt-o.AltFt) < 2500:
		p.Tank = ""
		e.Say(p, "", "", "you are with the tanker, call the tanker on its own frequency, report refuel complete")
		return true
	case d < config.Tanker.Near && !p.TankNear:
		p.TankNear, p.TankAt = true, e.Now()
		alt := "same altitude"
		if x := t.AltFt - o.AltFt; math.Abs(x) >= 300 {
			alt = fmt.Sprintf("%d feet %s", phrase.Round(math.Abs(x), 100), map[bool]string{true: "above", false: "below"}[x > 0])
		}
		slow := ""
		if o.GS > t.GS+120 {
			slow = fmt.Sprintf(", reduce speed, closure %d knots", phrase.Round(o.GS-t.GS, 10))
		}
		e.Say(p, "", "", "tanker %s, %s, %s%s, join on the left side, report visual", phrase.Clock(t.Pos.Sub(o.Pos).Hdg(), o.Trk), phrase.Miles(d), alt, slow)
		return true
	case d >= config.Tanker.Near && since > config.Tanker.EveryFar:
		h := Cutoff(o, t)
		if math.Abs(geo.AngDiff(h, p.VecHdg)) > 12 || since > config.Tanker.Refresh {
			p.TankAt, p.VecHdg = e.Now(), h
			e.Say(p, "", "", "steer %s, tanker %s, %s", e.Mag(h), phrase.Miles(d), model.Thousands(t.AltFt))
			return true
		}
	}
	return false
}
