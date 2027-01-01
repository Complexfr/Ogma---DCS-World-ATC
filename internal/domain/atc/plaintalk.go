package atc

import (
	"ogma/internal/domain/aircraft"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/traffic"
)

// plainTalk answers these requests. True if the message is handled.
func (e *Engine) plainTalk(p *model.Pilot, q nlu.Parsed, o *traffic.Track) bool {
	ground := o != nil && o.Ground
	switch q.Intent {
	case "myalt":
		if o == nil {
			e.Say(p, "", "", "I do not have your position")
			return true
		}
		if ground {
			e.Say(p, "", "", "you appear to be on the ground")
			return true
		}
		e.Say(p, "", "", "I read %d feet", phrase.Round(o.AltFt, 100))
	case "number":
		if o == nil || ground {
			e.Say(p, "", "", "you are number 1")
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
		n, t, _ := e.Sequence(p, arr, own)
		e.Say(p, "", "", "%s", e.FollowText(n, t, arr))
	case "rwychange":
		e.Say(p, "", "", "say requested runway")
	case "rwystate":
		if t := e.RunwayBusy(p); t != nil {
			e.Say(p, "", "", "%s on the runway", aircraft.Of(t.Type).Spoken)
			return true
		}
		e.Say(p, "", "", "runway %s is clear", e.Dep(p))
	case "turnafter":
		side := "left"
		if nlu.ReRightTurn.MatchString(q.Norm) {
			side = "right"
		}
		e.Say(p, "", "", "%s turn after departure approved", side)
	default:
		return false
	}
	return true
}
