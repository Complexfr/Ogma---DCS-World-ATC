package atc

import (
	"fmt"
	"strings"

	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
)

// Receive handles a transmission made on specific frequencies. Returns an
// explanation if nobody could hear it.
func (e *Engine) Receive(p *model.Pilot, text string, tuned []float64) string {
	e.OnAir = true
	l := e.Listeners(tuned)
	if len(l) == 0 {
		return e.Deaf(tuned)
	}
	if len(l) == 1 && station.IsSide(l[0].Svc) {
		return e.HearSide(l[0].Svc, text)
	}
	q := nlu.Parse(text, p.Accepted(), e.Prior(p), e.F)
	if svc := e.Addressed(text); svc != "" { // several radios listened to: the name called decides
		for _, h := range l {
			if h.Svc == svc {
				return e.HearSide(svc, text)
			}
		}
	}
	pick := e.pickListener(p, q, l)
	if pick < 0 {
		pick, text = misheardStation(q, l, text)
	}
	if pick < 0 {
		return wrongFrequency(q, l[0].F, tuned)
	}
	h := l[pick]
	if station.IsSide(h.Svc) {
		return e.HearSide(h.Svc, text)
	}
	if h.F != e.F {
		e.SetField(h.F)
		p = e.Pilot(p.ID, p.Callsign)
	}
	if !e.InReach(h.Svc) {
		return desk.TooFar
	}
	e.tuneTo(p, h)
	e.WeakNote(p, p.Svc)
	e.Hear(p, text)
	return ""
}

// pickListener chooses who answers among the positions that hear the message, -1 if
// it is for none of them.
func (e *Engine) pickListener(p *model.Pilot, q nlu.Parsed, l []phrase.Heard) int {
	pick := -1
	for i, h := range l {
		if q.Station != nil && q.Station != h.F.Main() || q.Svc != "" && q.Svc != h.Svc {
			continue
		}
		if pick < 0 || h.Svc == p.Svc || p.Svc == "" && h.Svc == e.Need(p, q) {
			pick = i
		}
	}
	return pick
}

// misheardStation: name matched to another airfield by mistake, the frequency settles
// it. Gives the position, -1 if there is none, and the corrected message.
func misheardStation(q nlu.Parsed, l []phrase.Heard, text string) (int, string) {
	if q.Station == nil || q.Svc == "" || strings.Contains(nlu.PlainText(text), nlu.PlainText(q.Station.Name)) {
		return -1, text
	}
	at := phrase.ReSvcWord.FindStringIndex(text)
	for i, h := range l {
		if h.Svc == q.Svc && at != nil && at[0] < 24 {
			return i, h.F.Main().Name + " " + text[at[0]:]
		}
	}
	return -1, text
}

// wrongFrequency tells the player where the station they called can be reached.
func wrongFrequency(q nlu.Parsed, heard *geo.Airfield, tuned []float64) string {
	f, svc := q.Station, q.Svc
	if f == nil {
		f = heard
	}
	if svc == "" {
		svc = station.Tower
	}
	name, freq := f.Name+" "+station.Names[svc], ""
	if station.EnRoute(svc) {
		z := geo.ZoneOf[f]
		if z.Old {
			return "aucun contrôle en route sur ce théâtre"
		}
		name, freq = z.Station(svc), station.Mhz(z.Freqs(svc)[:1])
	} else {
		freq = f.FreqText(svc)
	}
	return fmt.Sprintf("%s est sur %s, tu émets sur %s", name, freq, station.Mhz(tuned))
}

// tuneTo notes the position the pilot is now talking to.
func (e *Engine) tuneTo(p *model.Pilot, h phrase.Heard) {
	if h.Zone != nil && station.EnRoute(p.Svc) && p.Zone != h.Zone {
		p.Greeted = false
	}
	handed := p.NewZone && h.Zone == p.Next
	e.Arrived(p, h)
	if p.Svc == h.Svc && handed {
		p.NewZone, p.Sent, p.New, p.LastKind, p.Confirm = false, "", true, "", nil
	}
	if p.Svc != h.Svc {
		e.changePosition(p, h.Svc)
	}
	if !e.SaidHere(p) { // the same position may only have become known, with the radios of the cockpit
		p.Wrong = nil
	}
}

// changePosition forgets what only concerned the previous position.
func (e *Engine) changePosition(p *model.Pilot, svc string) {
	p.NewZone = false
	if o := e.Track(p); o != nil && p.XP.Ided && e.Density(p, o) == desk.DenHeavy {
		p.XP.Ided = false // dense traffic: each unit does its own identification
	}
	if p.XP.Wait {
		p.XP = model.XPDR{}
	}
	from := ""
	if p.Sent == svc {
		from = p.Svc
	}
	p.Svc, p.Greeted, p.LastKind, p.LastRwy, p.Confirm = svc, false, "", "", nil
	p.From, p.Sent, p.New = from, "", true
	if from == "" {
		p.Want = nil
	}
}
