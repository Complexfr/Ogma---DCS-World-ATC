// Package civil runs the flight outside the airfield: instrument flight, regimes, transponder, plans, slots.
package civil

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/flightdata"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/atc/tower"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// Instruments runs instrument flight, from the clearance to the threshold.
type Instruments struct {
	*desk.Desk
	Transponder *flightdata.Transponder
	Plans       *flightdata.Plans
	Runway      *tower.Runway
	Vectors     *tower.Vectors
}

// Instrument flight: clearance, departure, arrival, holding, ILS approach or radar
// approach down to the threshold, missed approach. ICAO phraseology, precision
// guidance following military practice.

// Aircraft with no ILS receiver usable on land: radar guidance by default.
var noILS = []string{"FA-18", "F-14", "F-5", "F-86", "F-4E", "AV8", "MiG-", "Su-", "J-11", "JF-17", "L-39", "AJS37", "Mi-", "Ka-", "UH-", "SA342", "AH-", "OH-", "P-", "Bf", "FW-", "Spit", "Mosq", "I-16", "TF-"}

func hasILS(typ string) bool {
	for _, x := range noILS {
		if strings.HasPrefix(typ, x) {
			return false
		}
	}
	return true
}

var (
	reFL     = phrase.RegexpMust(`\b(?:flight level|level|fl) ?(\d(?: ?\d){1,2})\b`)
	reAngels = phrase.RegexpMust(`\b(?:angels?|angel) ?(\d(?: ?\d)?)\b`)
	reThou   = phrase.RegexpMust(`\b(\d(?: ?\d)?) ?(?:thousand)(?: ?(\d) ?hundred)?\b`)
	reFeet   = phrase.RegexpMust(`\b(\d{4,5}) ?(?:feet|ft)\b`)
	ReNonNum = phrase.RegexpMust(`[^0-9]+`)
)

// LevelOf reads a requested altitude or level, in feet.
func LevelOf(n string) int {
	num := func(s string) int { v, _ := strconv.Atoi(ReNonNum.ReplaceAllString(s, "")); return v }
	if m := reFL.FindStringSubmatch(n); m != nil {
		v := num(m[1])
		if v < 100 && len(ReNonNum.ReplaceAllString(m[1], "")) < 3 {
			v *= 10
		}
		return v * 100
	}
	if m := reAngels.FindStringSubmatch(n); m != nil {
		return num(m[1]) * 1000
	}
	if m := reThou.FindStringSubmatch(n); m != nil {
		return num(m[1])*1000 + num(m[2])*100
	}
	if m := reFeet.FindStringSubmatch(n); m != nil {
		return num(m[1])
	}
	return 0
}

// ---- Clearance -------------------------------------------------------------

func (e *Instruments) clearance(p *model.Pilot, q nlu.Parsed) {
	i := &p.IFR
	dest, lvl := model.DestOf(q.Norm, e.F), LevelOf(q.Norm)
	if p.Rule != "I" {
		p.Rule = "I"
	}
	e.Transponder.CodeFor(p)
	if dest != nil {
		i.Dest = dest
	} else if i.Dest == nil && e.Plans.Plan.Dest != nil && e.Plans.Plan.Dest.Map == e.F.Map && e.Plans.Plan.Dest != e.F.Main() {
		i.Dest = e.Plans.Plan.Dest // flight plan filed in Ogma
	}
	if lvl > 0 {
		i.Level = lvl
	} else if i.Level == 0 {
		i.Level = e.Plans.Plan.Level
	}
	if i.Level == 0 {
		i.Level = 15000
	}
	i.On, i.BadRB = true, 0
	e.PickDep(p, q)
	if r, _ := model.RegimeOf(q.Norm); r != "" {
		p.Reg = r
	}
	as := ""
	if p.Reg == station.CAM {
		as = geo.ZoneOf[e.F].RegimeText(station.CAM, "I") + ", "
	}
	limit := "the training area"
	if i.Dest != nil {
		limit = i.Dest.Name
		if f := e.Plans.FiledPlan(); f != nil && f.Plan.Route != "" && i.Dest == e.Plans.Plan.Dest {
			limit += " via flight planned route"
		}
	}
	first := min(i.Level, e.firstLevel())
	sq := ""
	if p.Code != "" {
		sq = ", squawk " + p.Code
		if p.Reg == station.CAM {
			sq += e.Transponder.MilModes(p, true)
		}
	}
	expect := ""
	if i.Level > first {
		expect = fmt.Sprintf(", expect %s with departure", e.Lvl(i.Level))
	}
	e.Say(p, "clearance", p.Rwy, "%scleared to %s, runway %s, %s, climb %s%s%s", as, limit, p.Rwy, e.depRoute(p.Rwy), e.Lvl(first), expect, sq)
}

// firstLevel is the initial altitude on departure.
func (e *Instruments) firstLevel() int { return e.VecFt(5000) }

// depRoute: straight ahead if the terrain allows it, otherwise on the pattern side.
func (e *Instruments) depRoute(rwy string) string {
	if e.F.Flat || e.F.CanVector(e.F.Other(rwy)) {
		return "after departure climb runway heading"
	}
	h := e.F.RwyHdg(rwy) + 90*float64(e.F.PatternSide(rwy))
	return fmt.Sprintf("after departure turn %s heading %s, maintain own terrain separation", geo.SideWord(e.F.PatternSide(rwy)), e.Mag(h))
}

// ClearanceReadback checks the clearance readback.
func (e *Instruments) ClearanceReadback(p *model.Pilot, q *nlu.Parsed) bool {
	i := &p.IFR
	said := ReNonNum.ReplaceAllString(q.Norm, "")
	switch {
	case q.Intent == "sayagain" || q.Request || q.Intent == "negative" || q.Intent == "mayday" || q.Intent == "standby":
		return false
	case p.Code == "" && (q.Intent == "ack" || q.Intent == "ifr" || q.Intent == "regime"):
		e.Say(p, "", "", "report ready for start-up")
	case p.Code == "":
		return false
	case strings.Contains(said, p.Code):
		e.Say(p, "", "", "readback correct, report ready for start-up")
	case i.BadRB > 0:
		e.Say(p, "", "", "squawk %s, report ready for start-up", p.Code) // one correction is enough
	case len(said) >= 4:
		i.BadRB++
		e.Say(p, "clearance", p.Rwy, "negative, squawk %s, confirm squawk", p.Code)
	case q.Intent == "ack" || q.Intent == "" || q.Score < 0.55 || q.Intent == "ifr":
		i.BadRB++
		e.Say(p, "clearance", p.Rwy, "read back squawk code")
	default:
		return false
	}
	return true
}

// ---- Departure and cruise --------------------------------------------------

func (e *Instruments) IfrDepart(p *model.Pilot, o *traffic.Track) {
	i := &p.IFR
	p.Phase = model.PhDep
	route := "resume own navigation"
	if i.Dest != nil {
		v := i.Dest.Local(e.F.Lat, e.F.Lon).Mul(-1)
		if x := i.Dest.Center(); true {
			lat, lon := i.Dest.Geo(x)
			v = e.F.Local(lat, lon).Sub(o.Pos)
		}
		route = fmt.Sprintf("own navigation direct %s, heading %s, %s", i.Dest.Name, e.Mag(v.Hdg()), phrase.Miles(v.Len()))
	}
	lv := ""
	if i.Level > int(o.AltFt)+300 {
		lv = "climb " + e.Lvl(i.Level) + ", "
	}
	e.Say(p, "", "", "identified, %s%s", lv, route)
}

// Level handles a request to change altitude.
func (e *Instruments) Level(p *model.Pilot, q nlu.Parsed, o *traffic.Track) {
	v := LevelOf(q.Norm)
	if o == nil || o.Ground {
		e.Say(p, "", "", "roger, expect further climb with departure")
		return
	}
	if v == 0 {
		e.Say(p, "", "", "say requested level")
		return
	}
	if low := e.Lowest(o); v < low {
		e.Say(p, "", "", "unable, minimum %s due to terrain", e.SafeLvl(low))
		return
	}
	verb := "climb"
	if float64(v) < o.AltFt {
		verb = "descend"
	}
	own := ""
	if e.InLayer(v) {
		own = fmt.Sprintf("%d feet not available, transition layer, ", v)
		if v = e.Tl() * 100; verb == "descend" {
			v = e.Ta()
		}
	}
	if !p.IFR.On {
		own += "remain V F R, "
	} else {
		p.IFR.Level = v
	}
	if geo.Reliefs[e.F.Map] == nil && verb == "descend" {
		own += "maintain own terrain separation, "
	}
	e.Say(p, "", "", "%s%s %s%s%s", own, verb, e.Lvl(v), e.LevelDown(p, o, v), e.TrafficTail(p))
}

// ---- Arrival and approach --------------------------------------------------

// approachFor picks the approach: the one requested, or else according to the aircraft.
func (e *Instruments) approachFor(p *model.Pilot, q nlu.Parsed, o *traffic.Track) string {
	n := " " + q.Norm + " "
	switch {
	case strings.Contains(n, " ils "):
		return model.AppILS
	case strings.Contains(n, " radar ") || strings.Contains(n, " par ") || strings.Contains(n, " gca ") || strings.Contains(n, "precision") || strings.Contains(n, "talkdown") || strings.Contains(n, "surveillance"):
		return model.AppRadar
	}
	if hasILS(o.Type) {
		return model.AppILS
	}
	return model.AppRadar
}

func (e *Instruments) WantIFR(p *model.Pilot, q nlu.Parsed) {
	o := e.Track(p)
	if o == nil {
		if p.Phase == model.PhNew || p.Phase == model.PhStart {
			e.clearance(p, q)
			return
		}
		e.Say(p, "", "", "unable, no radar contact, continue own navigation, report runway in sight")
		return
	}
	if o.Ground {
		e.clearance(p, q)
		return
	}
	i := &p.IFR
	if d := model.DestOf(q.Norm, e.F); d != nil {
		i.On, i.Dest = true, d // plan filed in flight
		if v := LevelOf(q.Norm); v > 0 {
			i.Level = v
		} else if i.Level == 0 {
			i.Level = phrase.Round(math.Max(o.AltFt, 5000), 1000)
		}
		e.IfrDepart(p, o)
		return
	}
	i.On = true
	app := e.approachFor(p, q, o)
	e.SetArr(p, q)
	other := e.F.Other(p.Rwy)
	if app == model.AppILS && e.F.ILS(p.Rwy) == "" && e.F.ILS(other) != "" && q.Runway == "" && e.Tail(other) <= e.Vectors.TailMax() {
		p.Rwy = other
	}
	pre := ""
	if app == model.AppILS && e.F.ILS(p.Rwy) == "" {
		app = model.AppRadar
		pre = "I L S not available runway " + p.Rwy + ", "
	}
	if app == model.AppRadar && e.F.ILS(p.Rwy) == "" {
		e.Vectors.Guidable(p, q)
	}
	if app == model.AppRadar && !e.F.CanVector(p.Rwy) && e.F.ILS(p.Rwy) == "" {
		e.Vectors.WantVectors(p, nlu.Parsed{Intent: "vectors", Request: true, Runway: p.Rwy}) // explains the refusal and offers a visual entry
		return
	}
	*i = model.IFR{On: true, Dest: i.Dest, Level: i.Level, App: app, Out: i.Out}
	p.Via, p.Kind, p.Overhead, p.Circuits = "", "stop", false, false
	if q.Kind != "" {
		p.Kind = q.Kind
	}
	if !e.F.CanVector(p.Rwy) {
		p.Phase, p.Vector, i.Fix = model.PhInbound, false, true
		fix := e.F.From(p.Rwy, 10*geo.Nm, 0)
		what := "report established"
		if app == model.AppRadar {
			what = "expect radar talkdown from there"
		}
		e.Say(p, "vector", p.Rwy, "%sidentified, unable vectors due to terrain, own navigation and terrain separation to 10 mile final, heading %s, %s, then cleared %s approach runway %s%s, %s", pre, e.Mag(fix.Sub(o.Pos).Hdg()), phrase.Miles(fix.Sub(o.Pos).Len()), appName(app), p.Rwy, e.ilsText(p), what)
		return
	}
	if msg := e.LandSide(p, o); msg != "" {
		i.App = ""
		e.Say(p, "vector", "", "unable vectors in your sector due to terrain, own navigation to %s, then request the approach again", msg)
		return
	}
	p.Phase, p.Vector, p.VecAt, p.VecStage, p.VecAlt, p.VecHdg = model.PhInbound, true, time.Time{}, 0, 0, -1
	e.Vectors.Vector(p, o, fmt.Sprintf("%sidentified, vectors for %s approach runway %s%s, %s", pre, appName(app), p.Rwy, e.ilsText(p), e.QnhText()))
}

func appName(a string) string {
	if a == model.AppILS {
		return "I L S"
	}
	return "precision radar"
}

func (e *Instruments) ilsText(p *model.Pilot) string {
	if p.IFR.App != model.AppILS {
		return ""
	}
	return ", frequency " + e.F.ILS(p.Rwy)
}

// Holding gives a hold on the arrival course, where the terrain is safe.
func (e *Instruments) Holding(p *model.Pilot, q nlu.Parsed, o *traffic.Track) {
	if o == nil || o.Ground {
		e.Say(p, "hold", "", "hold position")
		return
	}
	e.SetArr(p, q)
	p.Vector, p.Via, p.Phase = false, "", model.PhInbound
	p.IFR.Hold, p.IFR.App, p.IFR.Talk = true, "", false
	if !e.F.CanVector(p.Rwy) {
		e.Say(p, "", "", "hold at present position, maintain %s, own terrain separation, report ready for approach", e.Lvl(phrase.Round(o.AltFt, 500)))
		return
	}
	fix := e.F.From(p.Rwy, 10*geo.Nm, 0)
	v := fix.Sub(o.Pos)
	e.Say(p, "", "", "hold at 10 mile final runway %s, heading %s, %s, inbound track %s, %s turns, 1 minute legs, maintain %s, no delay expected, report ready for approach", p.Rwy, e.Mag(v.Hdg()), phrase.Miles(v.Len()), e.Mag(e.F.RwyHdg(p.Rwy)), geo.SideWord(e.F.PatternSide(p.Rwy)), e.SafeLvl(e.Above(fix, 8*geo.Nm, e.VecFt(4000))))
}

// Established: the aircraft is on the final course, reported by the pilot or observed.
func (e *Instruments) Established(p *model.Pilot, o *traffic.Track, said bool) {
	i := &p.IFR
	if !e.OnAxis(p, o, 1) {
		d, c := e.F.Rel(p.Rwy, o.Pos)
		if said {
			side := "right"
			if c < 0 {
				side = "left"
			}
			if d < 0 {
				e.Say(p, "", "", "negative, you have passed the runway, say your intentions")
			} else {
				e.Say(p, "", "", "you are %.1f miles %s of the localiser, continue, report established", math.Abs(c)/geo.Nm, side)
			}
		}
		return
	}
	i.Fix, i.Est = false, true
	p.Phase = model.PhPattern
	if p.Svc == "" || p.Svc == station.Tower {
		e.Runway.Landing(p, false)
		return
	}
	e.Say(p, "contact", "", "%s", e.Handoff(p, station.Tower, ""))
}

// IfrWatch follows an instrument approach. True if there is nothing else to do.
func (e *Instruments) IfrWatch(p *model.Pilot, o *traffic.Track, quiet bool) bool {
	i := &p.IFR
	if i.App == "" {
		return false
	}
	if o.Ground {
		i.Talk = false
		if p.Phase != model.PhCleared {
			i.App = ""
		}
		return false
	}
	if i.Talk {
		e.talkdown(p, o)
		return true
	}
	if i.Fix {
		if i.App == model.AppRadar && e.OnAxis(p, o, 1.5) {
			if d, _ := e.F.Rel(p.Rwy, o.Pos); d < 11*geo.Nm {
				i.Fix, i.Est, i.Talk, i.TalkMi, i.Descent, i.Dh = false, true, true, 99, 0, false
				p.Phase, i.TurnHdg = model.PhPattern, ""
				return true
			}
		}
		if i.App == model.AppILS && e.OnAxis(p, o, 0.3) && quiet && e.Now().Sub(p.LastAt) > 15*time.Second && math.Abs(geo.AngDiff(o.Trk, e.F.RwyHdg(p.Rwy))) < 12 {
			e.Established(p, o, false)
			return true
		}
		if d, c := e.F.Rel(p.Rwy, o.Pos); e.F.CanVector(p.Rwy) && quiet && d < 4*geo.Nm && math.Abs(c) > 1*geo.Nm {
			// Final course missed: another approach.
			i.Fix = false
			p.Phase, p.Vector, p.VecStage, p.VecAlt, p.VecHdg, p.VecAt = model.PhInbound, true, 0, 0, -1, time.Time{}
			e.Vectors.Vector(p, o, "you have missed the final approach course, vectors for another approach, ")
		}
		return true
	}
	return false
}

const glide = 3.0

// talkdown gives the heading, the position on the glidepath and the distance,
// without waiting for a reply.
func (e *Instruments) talkdown(p *model.Pilot, o *traffic.Track) {
	i, now := &p.IFR, e.Now()
	d, c := e.F.Rel(p.Rwy, o.Pos)
	mi := d / geo.Nm
	h := o.AltFt - e.F.ElevFt
	path := d/geo.Ft*math.Tan(glide*geo.Rad) + 50
	off := math.Atan2(c, d+0.15*geo.Nm) / geo.Rad // angular deviation, positive to the right
	dev := math.Atan2((h-path)*geo.Ft, d) / geo.Rad
	if mi < 0.35 {
		i.Talk = false
		e.Say(p, "", "", "approaching threshold, continue visually")
		return
	}
	if mi < 3.5 && math.Abs(off) > 6 || mi < 2 && dev < -1 || mi < 3.5 && dev > 2.5 {
		why := "too far off course"
		if math.Abs(off) <= 6 {
			why = "too low"
			if dev > 0 {
				why = "too high"
			}
		}
		e.Missed(p, why+", ")
		return
	}
	if p.Phase != model.PhCleared && mi < 4 {
		// The approach has the tower's agreement, or the aircraft goes around.
		_, a, gap := e.Sequence(p, p.Rwy, d)
		if busy := e.RunwayBusy(p); busy == nil && e.HeadOn(p) == nil && (a == nil || gap > 2.5*geo.Nm) {
			p.Phase, p.Pending, p.Touched = model.PhCleared, "", false
			e.Say(p, "", "", "runway %s, %s%s", p.Rwy, e.WindText(), e.ClearText(p))
			i.TalkAt = now.Add(5 * time.Second)
			return
		} else if mi < 1.5 {
			e.Missed(p, "traffic on the runway, ")
			return
		}
	} else if p.Phase == model.PhCleared && mi < 1.2 && e.RunwayBusy(p) != nil {
		e.Missed(p, "traffic on the runway, ")
		return
	}
	if now.Before(i.TalkAt) {
		return
	}
	var l []string
	if n := int(math.Ceil(mi)); n < i.TalkMi && math.Abs(mi-math.Round(mi)) < 0.3 && math.Round(mi) >= 1 {
		i.TalkMi = int(math.Round(mi))
		l = append(l, phrase.Miles(d)+" from touchdown")
	}
	// Heading: bring back to the final course and correct for wind.
	crs := e.F.RwyHdg(p.Rwy)
	wca := 0.0
	if e.WindOK && o.GS > 80 {
		wca = math.Asin(geo.Clamp(e.WindKt*math.Sin((e.WindDir+e.F.MagVar-crs)*geo.Rad)/o.GS, -0.4, 0.4)) / geo.Rad
	}
	cut := geo.Clamp(-off*5, -30, 30)
	n := phrase.Round(geo.Norm360(crs+cut+wca-e.F.MagVar), 1) % 360
	if n == 0 {
		n = 360
	}
	hd := fmt.Sprintf("%03d", n)
	old, _ := strconv.Atoi(i.TurnHdg)
	switch {
	case i.TurnHdg == "" || math.Abs(geo.AngDiff(float64(n), float64(old))) >= 3:
		dir := "turn right"
		if i.TurnHdg != "" && geo.AngDiff(float64(n), float64(old)) < 0 || i.TurnHdg == "" && geo.AngDiff(crs+cut, o.Trk) < 0 {
			dir = "turn left"
		}
		i.TurnHdg = hd
		l = append(l, dir+" heading "+hd)
	}
	switch a := math.Abs(off); {
	case a < 0.7:
		l = append(l, "on course")
	default:
		w := "slightly "
		if a > 2.5 {
			w = "well "
		}
		if off > 0 {
			l = append(l, w+"right of course")
		} else {
			l = append(l, w+"left of course")
		}
	}
	// Glidepath.
	below := (path - h) * geo.Ft // still to fly at this level before the glidepath
	toGo := below / math.Tan(-glide*geo.Rad) * -1
	switch {
	case i.Descent < 2 && toGo > 0 && (mi < 4 || o.VS < -350 && toGo < 3*geo.Nm):
		i.Descent = 2 // already descending below the glidepath
	case i.Descent == 0 && toGo > 1*geo.Nm+o.GS*geo.Kt*6:
	case i.Descent == 0 && toGo > o.GS*geo.Kt*6:
		i.Descent = 1
		l = append(l, "approaching glide path")
	case i.Descent < 2 && toGo > o.GS*geo.Kt*2 && i.Descent == 1:
	case i.Descent < 2:
		i.Descent = 2
		l = append(l, "begin descent now")
	case !i.Dh && h < 260:
		i.Dh = true
		l = append(l, "at decision height")
	default:
		switch {
		case dev > 0.7:
			l = append(l, "well above glide path, increase rate of descent")
		case dev > 0.25:
			l = append(l, "slightly above glide path")
		case dev < -0.6:
			l = append(l, "well below glide path, reduce rate of descent")
		case dev < -0.2:
			l = append(l, "slightly below glide path")
		default:
			l = append(l, "on glide path")
		}
	}
	t := strings.Join(l, ", ")
	if i.Descent == 0 && len(l) == 1 && l[0] == "on course" && now.Sub(p.LastAt) < 14*time.Second {
		return // level and on course: a call now and then is enough
	}
	i.TalkAt = now.Add(2500*time.Millisecond + time.Duration(len(phrase.Spoken(t))*62)*time.Millisecond)
	p.Greeted = true
	e.Say(p, "", "", "%s", t)
}

// Missed: missed approach, on the side where the terrain is safe.
func (e *Instruments) Missed(p *model.Pilot, pre string) {
	i := &p.IFR
	rad := i.App == model.AppRadar && p.Svc != station.Tower
	i.Talk, i.Fix, i.Est, i.Descent, i.Out = false, false, false, 0, e.Now().Add(75*time.Second)
	side := e.F.PatternSide(p.Rwy)
	h := geo.Norm360(e.F.RwyHdg(p.Rwy) + 180)
	p.Pending, p.Extend, p.Touched, p.From = "", false, false, ""
	p.Phase = model.PhInbound
	next := *p.Want0("ifr", i.App)
	tail := ""
	if p.Svc == "" || rad {
		// Same position: the guidance resumes by itself.
		if e.F.CanVector(p.Rwy) {
			p.Vector, p.VecStage, p.VecAlt, p.VecHdg, p.VecAt = true, 0, e.MissedAlt(p.Rwy), h, e.Now().Add(25*time.Second)
			tail = ", expect vectors for another approach"
		} else {
			i.App = ""
			tail = ", say your intentions"
		}
	} else {
		p.Want = &next
		i.App = ""
		tail = ", " + e.Handoff(p, station.Approach, "")
	}
	e.Say(p, "goaround", p.Rwy, "%sgo around, climb %s, turn %s heading %s%s", pre, e.SafeLvl(e.MissedAlt(p.Rwy)), geo.SideWord(side), e.Mag(h), tail)
}
