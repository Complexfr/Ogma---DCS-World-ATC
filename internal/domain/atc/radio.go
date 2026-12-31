package atc

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
)

// Listeners finds the positions in range that listen to one of the frequencies,
// the active airfield first, then from nearest to farthest.
func (e *Engine) Listeners(tuned []float64) []phrase.Heard {
	var l []phrase.Heard
	try := func(f *geo.Airfield) {
		for _, svc := range []string{station.Tower, station.Ground, station.Approach} {
			for _, x := range f.Freqs(svc) {
				for _, t := range tuned {
					if math.Abs(x-t) < 0.012 {
						l = append(l, phrase.Heard{F: f, Svc: svc, Zone: nil})
						goto next
					}
				}
			}
		next:
		}
	}
	for _, z := range geo.Zones {
		for _, svc := range []string{station.Civil, station.Military} {
			if z.Map == e.F.Map && slices.ContainsFunc(e.ZoneFreqs(z, svc), func(x float64) bool {
				return slices.ContainsFunc(tuned, func(t float64) bool { return math.Abs(x-t) < 0.012 })
			}) {
				l = append(l, phrase.Heard{F: e.F, Svc: svc, Zone: z})
			}
		}
	}
	if svc := e.SideListener(tuned); svc != "" {
		l = append(l, phrase.Heard{F: e.F, Svc: svc, Zone: nil})
	}
	try(e.F)
	if len(l) > 0 {
		return l
	}
	best, bd := []phrase.Heard(nil), 150*geo.Nm
	for _, f := range geo.Fields {
		if f == e.F.Main() || f.Map != e.F.Map || !e.called(f) {
			continue
		}
		d := f.Local(e.F.Lat, e.F.Lon).Len()
		if o := e.Tr.Own; o != nil {
			d = f.Local(e.F.Geo(o.Pos)).Len()
			if o.Ground && d > 15*geo.Nm { // on the ground, a distant airfield is only a frequency coincidence
				continue
			}
		}
		if d < bd {
			l = nil
			try(f)
			if len(l) > 0 {
				best, bd = l, d
			}
		}
	}
	return best
}

// Receive handles a transmission made on specific frequencies. Returns an
// explanation if nobody could hear it.
func (e *Engine) Receive(p *Pilot, text string, tuned []float64) string {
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
		if pick < 0 || h.Svc == p.Svc || p.Svc == "" && h.Svc == e.need(p, q) {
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
	if !e.inReach(h.Svc) {
		return TooFar
	}
	if h.Zone != nil && station.EnRoute(p.Svc) && (p.Zone != h.Zone || p.newZone) {
		p.Greeted = false
	}
	if h.Zone != nil {
		p.Zone = h.Zone
	}
	if p.Svc == h.Svc && p.newZone {
		p.newZone, p.Sent, p.New, p.LastKind, p.Confirm = false, "", true, "", nil
	}
	if p.Svc != h.Svc {
		p.newZone = false
		if o := e.track(p); o != nil && p.XP.Ided && e.density(p, o) == denHeavy {
			p.XP.Ided = false // dense traffic: each unit does its own identification
		}
		if p.XP.Wait {
			p.XP = XPDR{}
		}
		from := ""
		if p.Sent == h.Svc {
			from = p.Svc
		}
		p.Svc, p.Greeted, p.LastKind, p.LastRwy, p.Confirm = h.Svc, false, "", "", nil
		p.from, p.Sent, p.New = from, "", true
		if from == "" {
			p.Want = nil
		}
	}
	e.weakNote(p, p.Svc)
	e.Hear(p, text)
	return ""
}

// need tells which position handles a request, or "" if all of them can.
func (e *Engine) need(p *Pilot, q nlu.Parsed) string {
	o := e.track(p)
	ground := o != nil && o.Ground || o == nil && (p.Phase == PhNew || p.Phase == PhStart || p.Phase == PhTaxi || p.Phase == PhHold || p.Phase == PhRollout)
	parked := ground && (p.Phase == PhNew || p.Phase == PhStart) && (o == nil || !o.OnRunway(e.F) && o.Pos.Sub(e.HoldPos(p, p.dep(e))).Len() > 150)
	far := 0.0
	if o != nil {
		far = o.Pos.Sub(e.F.Center()).Len()
	}
	switch q.Intent {
	case "regime":
		if ground {
			return station.Ground
		}
		return ""
	case "local":
		if q.LocalRec && far > 20*geo.Nm {
			return station.Approach
		}
		if parked && !q.LocalRec && strings.Contains(q.Norm, "taxi") {
			return station.Ground
		}
		return ""
	case "startup", "taxi", "taxiback", "vacated", "progressive":
		if ground {
			return station.Ground
		}
	case "ready", "lineup", "takeoff":
		if parked {
			return station.Ground
		}
		return station.Tower
	case "circuits":
		if parked || p.Phase == PhTaxi {
			return station.Ground
		}
		return station.Tower
	case "cancel", "downwind", "base", "final", "initial", "break", "goaround":
		if p.IFR.App != "" && p.Svc == station.Approach {
			return ""
		}
		return station.Tower
	case "ifr", "cancelifr":
		if ground {
			return station.Ground
		}
		if q.Intent == "ifr" {
			return station.Approach
		}
	case "vectors", "holding", "follow":
		return station.Approach
	case "sfo", "highkey", "lowkey":
		return station.Tower
	case "landing":
		if p.Phase == PhPattern || p.Phase == PhCleared {
			return station.Tower
		}
		if far > 20*geo.Nm {
			return station.Approach
		}
	case "inbound", "overhead", "crossing", "position":
		if far > 20*geo.Nm {
			return station.Approach
		}
	}
	return ""
}

func (p *Pilot) dep(e *Engine) string {
	if p.Rwy != "" {
		return p.Rwy
	}
	_, d := e.Runways()
	return d
}

// wrong sends the pilot to the right position. True if it did.
func (e *Engine) wrong(p *Pilot, svc string) bool {
	if p.Svc == "" || svc == "" || p.Svc == svc || p.Svc == station.Approach && svc == station.Tower && p.Phase == PhDep {
		return false
	}
	if p.IFR.App == appRadar && svc == station.Tower {
		return false // approach keeps the aircraft down to the ground
	}
	if p.Svc == station.Tower && p.from == svc {
		return false // do not send a pilot back where they came from
	}
	e.transfer(p, svc)
	e.say(p, "contact", "", "%s", e.On(p, svc))
	return true
}

// transfer notes who the pilot is leaving for; the reminder waits one minute.
func (e *Engine) transfer(p *Pilot, svc string) {
	p.Sent, p.Told["handoff"] = svc, e.Now()
}

// On tells the pilot to contact a position.
func (e *Engine) On(p *Pilot, svc string) string {
	if z := geo.ZoneOf[e.F]; station.EnRoute(svc) {
		return e.contact(p, z.Station(svc), e.ZoneFreqs(z, svc))
	}
	return e.contact(p, e.F.Name+" "+station.Names[svc], e.F.Freqs(svc))
}

// handoff completes a message when what follows belongs to another position.
func (e *Engine) handoff(p *Pilot, svc, same string) string {
	if p.Svc == "" || p.Svc == svc {
		return same
	}
	e.transfer(p, svc)
	return e.On(p, svc)
}

// freqAsk answers "say Georgia Military frequency".
func (e *Engine) freqAsk(p *Pilot, q nlu.Parsed) {
	n, z := q.Norm, geo.ZoneOf[e.F]
	f := e.F
	if d := anyDest(n, e.F); d != nil {
		f = d
	}
	svc := q.Svc
	switch {
	case phrase.ReAskSide.MatchString(n) && geo.SideFreqs[e.F.Map] != nil && len(geo.SideFreqs[e.F.Map][station.Awacs]) > 0:
		e.say(p, "", "", "%s frequency %s", e.SideName(station.Awacs), FreqWords(geo.SideFreqs[e.F.Map][station.Awacs][0]))
		return
	case strings.Contains(n, "tower"):
		svc = station.Tower
	case strings.Contains(n, "ground"):
		svc = station.Ground
	case strings.Contains(n, "approach") || strings.Contains(n, "departure"):
		svc = station.Approach
	case strings.Contains(n, "atis") || strings.Contains(n, "information"):
		e.say(p, "", "", "%s information frequency %s", f.Name, FreqWords(f.AtisFreqs()[0]))
		return
	case z != nil && !z.Old && phrase.ReAskMil.MatchString(n):
		svc = station.Military
	case z != nil && !z.Old && phrase.ReAskCiv.MatchString(n):
		svc = station.Civil
	case f != e.F:
		svc = station.Tower
	default:
		e.say(p, "", "", "say again the station you need, tower, approach, control or military")
		return
	}
	if station.EnRoute(svc) {
		e.say(p, "", "", "%s frequency %s", z.Station(svc), FreqWords(e.ZoneFreqs(z, svc)[0]))
		return
	}
	e.say(p, "", "", "%s %s frequency %s", f.Name, station.Names[svc], FreqWords(f.Freqs(svc)[0]))
}
