package atc

import (
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/traffic"
)

// plainTalk answers these requests. True if the message is handled.
func (e *Engine) plainTalk(p *Pilot, q nlu.Parsed, o *traffic.Track) bool {
	ground := o != nil && o.Ground
	switch q.Intent {
	case "myalt":
		if o == nil {
			e.say(p, "", "", "I do not have your position")
			return true
		}
		if ground {
			e.say(p, "", "", "you appear to be on the ground")
			return true
		}
		e.say(p, "", "", "I read %d feet", phrase.Round(o.AltFt, 100))
	case "number":
		if o == nil || ground {
			e.say(p, "", "", "you are number 1")
			return true
		}
		arr, _ := e.Runways()
		if p.Rwy != "" {
			arr = p.Rwy
		}
		own := o.Pos.Sub(e.F.From(arr, 0, 0)).Len()
		if l, d := o.Leg(e.F, arr); l != "" {
			own = d
		}
		n, t, _ := e.sequence(p, arr, own)
		e.say(p, "", "", "%s", e.follow(n, t, arr))
	case "rwychange":
		e.say(p, "", "", "say requested runway")
	case "rwystate":
		if t := e.runwayBusy(p); t != nil {
			e.say(p, "", "", "%s on the runway", traffic.SpokenType(t.Type))
			return true
		}
		e.say(p, "", "", "runway %s is clear", p.dep(e))
	case "turnafter":
		side := "left"
		if nlu.ReRightTurn.MatchString(q.Norm) {
			side = "right"
		}
		e.say(p, "", "", "%s turn after departure approved", side)
	default:
		return false
	}
	return true
}
