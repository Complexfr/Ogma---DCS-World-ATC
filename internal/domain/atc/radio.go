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
	pick := -1
	if svc := e.Addressed(text); svc != "" { // several radios listened to: the name called decides
		for _, h := range l {
			if h.Svc == svc {
				return e.HearSide(svc, text)
			}
		}
	}
	for i, h := range l {
		if q.Station != nil && q.Station != h.F.Main() || q.Svc != "" && q.Svc != h.Svc {
			continue
		}
		if pick < 0 || h.Svc == p.Svc || p.Svc == "" && h.Svc == e.Need(p, q) {
			pick = i
		}
	}
	if pick < 0 && q.Station != nil && q.Svc != "" && !strings.Contains(nlu.PlainText(text), nlu.PlainText(q.Station.Name)) {
		// Misheard name, matched to another airfield: the frequency settles it.
		for i, h := range l {
			at := phrase.ReSvcWord.FindStringIndex(text)
			if h.Svc == q.Svc && at != nil && at[0] < 24 {
				pick, text = i, h.F.Main().Name+" "+text[at[0]:]
				break
			}
		}
	}
	if pick < 0 {
		f, svc := q.Station, q.Svc
		if f == nil {
			f = l[0].F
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
	if h.Zone != nil && station.EnRoute(p.Svc) && (p.Zone != h.Zone || p.NewZone) {
		p.Greeted = false
	}
	if h.Zone != nil {
		p.Zone = h.Zone
	}
	if p.Svc == h.Svc && p.NewZone {
		p.NewZone, p.Sent, p.New, p.LastKind, p.Confirm = false, "", true, "", nil
	}
	if p.Svc != h.Svc {
		p.NewZone = false
		if o := e.Track(p); o != nil && p.XP.Ided && e.Density(p, o) == desk.DenHeavy {
			p.XP.Ided = false // dense traffic: each unit does its own identification
		}
		if p.XP.Wait {
			p.XP = model.XPDR{}
		}
		from := ""
		if p.Sent == h.Svc {
			from = p.Svc
		}
		p.Svc, p.Greeted, p.LastKind, p.LastRwy, p.Confirm = h.Svc, false, "", "", nil
		p.From, p.Sent, p.New = from, "", true
		if from == "" {
			p.Want = nil
		}
	}
	e.WeakNote(p, p.Svc)
	e.Hear(p, text)
	return ""
}
