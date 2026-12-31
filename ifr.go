package main

import (
	"fmt"
	"math"
	"math/rand"
	"strconv"
	"strings"
	"time"
)

// Instrument flight: clearance, departure, arrival, holding, ILS approach or radar
// approach down to the threshold, missed approach. ICAO phraseology, precision
// guidance following military practice.

// ils gives the ILS frequency by runway in the Caucasus. Elsewhere, it comes from
// the DCS beacons, stored with the airfields.
var ils = map[string]string{
	"Batumi 13": "110.3", "Kobuleti 07": "111.5", "Senaki 09": "108.9", "Kutaisi 07": "109.75", "Vaziani 13": "108.75", "Vaziani 31": "108.75",
	"Tbilisi 13R": "110.3", "Tbilisi 31L": "108.9", "Mineralnye Vody 12": "111.7", "Mineralnye Vody 30": "109.3", "Nalchik 24": "110.5", "Beslan 10": "110.5", "Sochi 06": "111.1",
}

func (a *Airfield) ILS(rwy string) string {
	if f := a.Ils[rwy]; f != "" || a.Map != "Caucase" {
		return f
	}
	return ils[a.Name+" "+rwy]
}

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

const (
	appILS   = "ils"
	appRadar = "radar"
)

// IFR is the state of a pilot's instrument flight.
type IFR struct {
	On      bool
	Dest    *Airfield
	Level   int    // requested altitude, in feet
	App     string // approach in progress: appILS, appRadar or ""
	Fix     bool   // final course given, waiting for "established"
	Est     bool   // established
	Talk    bool   // continuous guidance on final
	Hold    bool
	badRB   int
	talkAt  time.Time
	talkMi  int
	descent int // 0: level, 1: approaching the glidepath, 2: descending
	dh      bool
	turnHdg string
	out     time.Time // missed approach: fly outbound until then
}

var (
	reFL     = regexpMust(`\b(?:flight level|level|fl) ?(\d(?: ?\d){1,2})\b`)
	reAngels = regexpMust(`\b(?:angels?|angel) ?(\d(?: ?\d)?)\b`)
	reThou   = regexpMust(`\b(\d(?: ?\d)?) ?(?:thousand)(?: ?(\d) ?hundred)?\b`)
	reFeet   = regexpMust(`\b(\d{4,5}) ?(?:feet|ft)\b`)
	reNonNum = regexpMust(`[^0-9]+`)
)

// levelOf reads a requested altitude or level, in feet.
func levelOf(n string) int {
	num := func(s string) int { v, _ := strconv.Atoi(reNonNum.ReplaceAllString(s, "")); return v }
	if m := reFL.FindStringSubmatch(n); m != nil {
		v := num(m[1])
		if v < 100 && len(reNonNum.ReplaceAllString(m[1], "")) < 3 {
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

// destOf looks for the airfield named in the request, other than the one called.
func destOf(n string, f *Airfield) *Airfield {
	for _, w := range strings.Fields(n) {
		if x := fieldKeys()[w]; x != nil && x != f && x.Map == f.Map {
			return x
		}
	}
	return nil
}

// anyDest also accepts the active airfield, for an aircraft already airborne.
func anyDest(n string, f *Airfield) *Airfield {
	if d := destOf(n, f); d != nil {
		return d
	}
	if strings.Contains(" "+n+" ", " "+joined(f.Name)+" ") {
		return f
	}
	return nil
}

func newSquawk() string {
	for {
		s := fmt.Sprintf("%d%d%d%d", 1+rand.Intn(6), rand.Intn(8), rand.Intn(8), rand.Intn(8))
		if !strings.HasSuffix(s, "00") {
			return s
		}
	}
}

// ---- Clearance -------------------------------------------------------------

func (e *Engine) clearance(p *Pilot, q Parsed) {
	i := &p.IFR
	dest, lvl := destOf(q.Norm, e.F), levelOf(q.Norm)
	if p.Rule != "I" {
		p.Rule = "I"
	}
	e.codeFor(p)
	if dest != nil {
		i.Dest = dest
	} else if i.Dest == nil && e.Plan.Dest != nil && e.Plan.Dest.Map == e.F.Map && e.Plan.Dest != e.F.main() {
		i.Dest = e.Plan.Dest // flight plan filed in Ogma
	}
	if lvl > 0 {
		i.Level = lvl
	} else if i.Level == 0 {
		i.Level = e.Plan.Level
	}
	if i.Level == 0 {
		i.Level = 15000
	}
	i.On, i.badRB = true, 0
	e.pickDep(p, q)
	if r, _ := regimeOf(q.Norm); r != "" {
		p.Reg = r
	}
	as := ""
	if p.Reg == regCAM {
		as = zoneOf[e.F].regimeText(regCAM, "I") + ", "
	}
	limit := "the training area"
	if i.Dest != nil {
		limit = i.Dest.Name
		if f := e.filedPlan(); f != nil && f.Plan.Route != "" && i.Dest == e.Plan.Dest {
			limit += " via flight planned route"
		}
	}
	first := min(i.Level, e.firstLevel())
	sq := ""
	if p.Code != "" {
		sq = ", squawk " + p.Code
		if p.Reg == regCAM {
			sq += e.milModes(p, true)
		}
	}
	expect := ""
	if i.Level > first {
		expect = fmt.Sprintf(", expect %s with departure", e.lvl(i.Level))
	}
	e.say(p, "clearance", p.Rwy, "%scleared to %s, runway %s, %s, climb %s%s%s", as, limit, p.Rwy, e.depRoute(p.Rwy), e.lvl(first), expect, sq)
}

// firstLevel is the initial altitude on departure.
func (e *Engine) firstLevel() int { return e.vecFt(5000) }

// depRoute: straight ahead if the terrain allows it, otherwise on the pattern side.
func (e *Engine) depRoute(rwy string) string {
	if e.F.Flat || e.F.CanVector(e.F.Other(rwy)) {
		return "after departure climb runway heading"
	}
	h := e.F.RwyHdg(rwy) + 90*float64(e.F.PatternSide(rwy))
	return fmt.Sprintf("after departure turn %s heading %s, maintain own terrain separation", sideWord(e.F.PatternSide(rwy)), e.mag(h))
}

// clearanceReadback checks the clearance readback.
func (e *Engine) clearanceReadback(p *Pilot, q *Parsed) bool {
	i := &p.IFR
	said := reNonNum.ReplaceAllString(q.Norm, "")
	switch {
	case q.Intent == "sayagain" || q.Request || q.Intent == "negative" || q.Intent == "mayday" || q.Intent == "standby":
		return false
	case p.Code == "" && (q.Intent == "ack" || q.Intent == "ifr" || q.Intent == "regime"):
		e.say(p, "", "", "report ready for start-up")
	case p.Code == "":
		return false
	case strings.Contains(said, p.Code):
		e.say(p, "", "", "readback correct, report ready for start-up")
	case i.badRB > 0:
		e.say(p, "", "", "squawk %s, report ready for start-up", p.Code) // one correction is enough
	case len(said) >= 4:
		i.badRB++
		e.say(p, "clearance", p.Rwy, "negative, squawk %s, confirm squawk", p.Code)
	case q.Intent == "ack" || q.Intent == "" || q.Score < 0.55 || q.Intent == "ifr":
		i.badRB++
		e.say(p, "clearance", p.Rwy, "read back squawk code")
	default:
		return false
	}
	return true
}

// ---- Departure and cruise --------------------------------------------------

func (e *Engine) ifrDepart(p *Pilot, o *Track) {
	i := &p.IFR
	p.Phase = phDep
	route := "resume own navigation"
	if i.Dest != nil {
		v := i.Dest.Local(e.F.Lat, e.F.Lon).Mul(-1)
		if x := i.Dest.Center(); true {
			lat, lon := i.Dest.Geo(x)
			v = e.F.Local(lat, lon).Sub(o.Pos)
		}
		route = fmt.Sprintf("own navigation direct %s, heading %s, %s", i.Dest.Name, e.mag(v.Hdg()), miles(v.Len()))
	}
	lv := ""
	if i.Level > int(o.AltFt)+300 {
		lv = "climb " + e.lvl(i.Level) + ", "
	}
	e.say(p, "", "", "identified, %s%s", lv, route)
}

// level handles a request to change altitude.
func (e *Engine) level(p *Pilot, q Parsed, o *Track) {
	v := levelOf(q.Norm)
	if o == nil || o.Ground {
		e.say(p, "", "", "roger, expect further climb with departure")
		return
	}
	if v == 0 {
		e.say(p, "", "", "say requested level")
		return
	}
	if low := e.lowest(o); v < low {
		e.say(p, "", "", "unable, minimum %s due to terrain", e.safeLvl(low))
		return
	}
	verb := "climb"
	if float64(v) < o.AltFt {
		verb = "descend"
	}
	own := ""
	if e.inLayer(v) {
		own = fmt.Sprintf("%d feet not available, transition layer, ", v)
		if v = e.tl() * 100; verb == "descend" {
			v = e.ta()
		}
	}
	if !p.IFR.On {
		own += "remain V F R, "
	} else {
		p.IFR.Level = v
	}
	if reliefs[e.F.Map] == nil && verb == "descend" {
		own += "maintain own terrain separation, "
	}
	e.say(p, "", "", "%s%s %s%s%s", own, verb, e.lvl(v), e.down(p, o, v), e.trafficTail(p))
}

// ---- Arrival and approach --------------------------------------------------

// approachFor picks the approach: the one requested, or else according to the aircraft.
func (e *Engine) approachFor(p *Pilot, q Parsed, o *Track) string {
	n := " " + q.Norm + " "
	switch {
	case strings.Contains(n, " ils "):
		return appILS
	case strings.Contains(n, " radar ") || strings.Contains(n, " par ") || strings.Contains(n, " gca ") || strings.Contains(n, "precision") || strings.Contains(n, "talkdown") || strings.Contains(n, "surveillance"):
		return appRadar
	}
	if hasILS(o.Type) {
		return appILS
	}
	return appRadar
}

// tailMax: tailwind accepted for a guided approach to the runway opposite the one
// in use. Higher when the weather rules out finishing visually.
func (e *Engine) tailMax() float64 {
	if e.imc() {
		return 10
	}
	return 5
}

// guidable switches to the opposite runway if it is the only one that allows radar guidance.
func (e *Engine) guidable(p *Pilot, q Parsed) {
	other := e.F.Other(p.Rwy)
	if q.Runway == "" && !e.F.CanVector(p.Rwy) && e.F.CanVector(other) && e.tail(other) <= e.tailMax() {
		p.Rwy = other
	}
}

func (e *Engine) wantIFR(p *Pilot, q Parsed) {
	o := e.track(p)
	if o == nil {
		if p.Phase == phNew || p.Phase == phStart {
			e.clearance(p, q)
			return
		}
		e.say(p, "", "", "unable, no radar contact, continue own navigation, report runway in sight")
		return
	}
	if o.Ground {
		e.clearance(p, q)
		return
	}
	i := &p.IFR
	if d := destOf(q.Norm, e.F); d != nil {
		i.On, i.Dest = true, d // plan filed in flight
		if v := levelOf(q.Norm); v > 0 {
			i.Level = v
		} else if i.Level == 0 {
			i.Level = round(math.Max(o.AltFt, 5000), 1000)
		}
		e.ifrDepart(p, o)
		return
	}
	i.On = true
	app := e.approachFor(p, q, o)
	e.setArr(p, q)
	other := e.F.Other(p.Rwy)
	if app == appILS && e.F.ILS(p.Rwy) == "" && e.F.ILS(other) != "" && q.Runway == "" && e.tail(other) <= e.tailMax() {
		p.Rwy = other
	}
	pre := ""
	if app == appILS && e.F.ILS(p.Rwy) == "" {
		app = appRadar
		pre = "I L S not available runway " + p.Rwy + ", "
	}
	if app == appRadar && e.F.ILS(p.Rwy) == "" {
		e.guidable(p, q)
	}
	if app == appRadar && !e.F.CanVector(p.Rwy) && e.F.ILS(p.Rwy) == "" {
		e.wantVectors(p, Parsed{Intent: "vectors", Request: true, Runway: p.Rwy}) // explains the refusal and offers a visual entry
		return
	}
	*i = IFR{On: true, Dest: i.Dest, Level: i.Level, App: app, out: i.out}
	p.via, p.Kind, p.Overhead, p.Circuits = "", "stop", false, false
	if q.Kind != "" {
		p.Kind = q.Kind
	}
	if !e.F.CanVector(p.Rwy) {
		p.Phase, p.Vector, i.Fix = phInbound, false, true
		fix := e.F.From(p.Rwy, 10*nm, 0)
		what := "report established"
		if app == appRadar {
			what = "expect radar talkdown from there"
		}
		e.say(p, "vector", p.Rwy, "%sidentified, unable vectors due to terrain, own navigation and terrain separation to 10 mile final, heading %s, %s, then cleared %s approach runway %s%s, %s", pre, e.mag(fix.Sub(o.Pos).Hdg()), miles(fix.Sub(o.Pos).Len()), appName(app), p.Rwy, e.ilsText(p), what)
		return
	}
	if msg := e.landSide(p, o); msg != "" {
		i.App = ""
		e.say(p, "vector", "", "unable vectors in your sector due to terrain, own navigation to %s, then request the approach again", msg)
		return
	}
	p.Phase, p.Vector, p.vecAt, p.vecStage, p.vecAlt, p.vecHdg = phInbound, true, time.Time{}, 0, 0, -1
	e.vector(p, o, fmt.Sprintf("%sidentified, vectors for %s approach runway %s%s, %s", pre, appName(app), p.Rwy, e.ilsText(p), e.qnhText()))
}

func appName(a string) string {
	if a == appILS {
		return "I L S"
	}
	return "precision radar"
}

func (e *Engine) ilsText(p *Pilot) string {
	if p.IFR.App != appILS {
		return ""
	}
	return ", frequency " + e.F.ILS(p.Rwy)
}

// holding gives a hold on the arrival course, where the terrain is safe.
func (e *Engine) holding(p *Pilot, q Parsed, o *Track) {
	if o == nil || o.Ground {
		e.say(p, "hold", "", "hold position")
		return
	}
	e.setArr(p, q)
	p.Vector, p.via, p.Phase = false, "", phInbound
	p.IFR.Hold, p.IFR.App, p.IFR.Talk = true, "", false
	if !e.F.CanVector(p.Rwy) {
		e.say(p, "", "", "hold at present position, maintain %s, own terrain separation, report ready for approach", e.lvl(round(o.AltFt, 500)))
		return
	}
	fix := e.F.From(p.Rwy, 10*nm, 0)
	v := fix.Sub(o.Pos)
	e.say(p, "", "", "hold at 10 mile final runway %s, heading %s, %s, inbound track %s, %s turns, 1 minute legs, maintain %s, no delay expected, report ready for approach", p.Rwy, e.mag(v.Hdg()), miles(v.Len()), e.mag(e.F.RwyHdg(p.Rwy)), sideWord(e.F.PatternSide(p.Rwy)), e.safeLvl(e.above(fix, 8*nm, e.vecFt(4000))))
}

// ifrFix gives the last heading to the final course.
func (e *Engine) ifrFix(p *Pilot, o *Track, h float64) {
	p.Vector, p.IFR.Fix = false, true
	p.vecHdg = h
	if p.IFR.App == appILS {
		e.say(p, "vector", p.Rwy, "%s, descend %s, cleared I L S approach runway %s, report established", e.turn(o, h), e.interceptText(p, o), p.Rwy)
		return
	}
	e.say(p, "vector", p.Rwy, "%s, descend %s, precision radar approach runway %s, check gear, do not acknowledge further instructions", e.turn(o, h), e.interceptText(p, o), p.Rwy)
}

func (e *Engine) onAxis(p *Pilot, o *Track, wide float64) bool {
	d, c := e.F.Rel(p.Rwy, o.Pos)
	return d > 0.5*nm && d < 14*nm && math.Abs(c) < wide*nm && math.Abs(c) < 0.15*d+0.1*nm && math.Abs(angDiff(o.Trk, e.F.RwyHdg(p.Rwy))) < 40
}

// established: the aircraft is on the final course, reported by the pilot or observed.
func (e *Engine) established(p *Pilot, o *Track, said bool) {
	i := &p.IFR
	if !e.onAxis(p, o, 1) {
		d, c := e.F.Rel(p.Rwy, o.Pos)
		if said {
			side := "right"
			if c < 0 {
				side = "left"
			}
			if d < 0 {
				e.say(p, "", "", "negative, you have passed the runway, say your intentions")
			} else {
				e.say(p, "", "", "you are %.1f miles %s of the localiser, continue, report established", math.Abs(c)/nm, side)
			}
		}
		return
	}
	i.Fix, i.Est = false, true
	p.Phase = phPattern
	if p.Svc == "" || p.Svc == svcTower {
		e.landing(p, false)
		return
	}
	e.say(p, "contact", "", "%s", e.handoff(p, svcTower, ""))
}

// ifrWatch follows an instrument approach. True if there is nothing else to do.
func (e *Engine) ifrWatch(p *Pilot, o *Track, quiet bool) bool {
	i := &p.IFR
	if i.App == "" {
		return false
	}
	if o.Ground {
		i.Talk = false
		if p.Phase != phCleared {
			i.App = ""
		}
		return false
	}
	if i.Talk {
		e.talkdown(p, o)
		return true
	}
	if i.Fix {
		if i.App == appRadar && e.onAxis(p, o, 1.5) {
			if d, _ := e.F.Rel(p.Rwy, o.Pos); d < 11*nm {
				i.Fix, i.Est, i.Talk, i.talkMi, i.descent, i.dh = false, true, true, 99, 0, false
				p.Phase, i.turnHdg = phPattern, ""
				return true
			}
		}
		if i.App == appILS && e.onAxis(p, o, 0.3) && quiet && e.Now().Sub(p.lastAt) > 15*time.Second && math.Abs(angDiff(o.Trk, e.F.RwyHdg(p.Rwy))) < 12 {
			e.established(p, o, false)
			return true
		}
		if d, c := e.F.Rel(p.Rwy, o.Pos); e.F.CanVector(p.Rwy) && quiet && d < 4*nm && math.Abs(c) > 1*nm {
			// Final course missed: another approach.
			i.Fix = false
			p.Phase, p.Vector, p.vecStage, p.vecAlt, p.vecHdg, p.vecAt = phInbound, true, 0, 0, -1, time.Time{}
			e.vector(p, o, "you have missed the final approach course, vectors for another approach, ")
		}
		return true
	}
	return false
}

const glide = 3.0

// talkdown gives the heading, the position on the glidepath and the distance,
// without waiting for a reply.
func (e *Engine) talkdown(p *Pilot, o *Track) {
	i, now := &p.IFR, e.Now()
	d, c := e.F.Rel(p.Rwy, o.Pos)
	mi := d / nm
	h := o.AltFt - e.F.ElevFt
	path := d/ft*math.Tan(glide*rad) + 50
	off := math.Atan2(c, d+0.15*nm) / rad // angular deviation, positive to the right
	dev := math.Atan2((h-path)*ft, d) / rad
	if mi < 0.35 {
		i.Talk = false
		e.say(p, "", "", "approaching threshold, continue visually")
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
		e.missed(p, why+", ")
		return
	}
	if p.Phase != phCleared && mi < 4 {
		// The approach has the tower's agreement, or the aircraft goes around.
		_, a, gap := e.sequence(p, p.Rwy, d)
		if busy := e.runwayBusy(p); busy == nil && e.headOn(p) == nil && (a == nil || gap > 2.5*nm) {
			p.Phase, p.Pending, p.touched = phCleared, "", false
			e.say(p, "", "", "runway %s, %s%s", p.Rwy, e.windText(), e.clearText(p))
			i.talkAt = now.Add(5 * time.Second)
			return
		} else if mi < 1.5 {
			e.missed(p, "traffic on the runway, ")
			return
		}
	} else if p.Phase == phCleared && mi < 1.2 && e.runwayBusy(p) != nil {
		e.missed(p, "traffic on the runway, ")
		return
	}
	if now.Before(i.talkAt) {
		return
	}
	var l []string
	if n := int(math.Ceil(mi)); n < i.talkMi && math.Abs(mi-math.Round(mi)) < 0.3 && math.Round(mi) >= 1 {
		i.talkMi = int(math.Round(mi))
		l = append(l, miles(d)+" from touchdown")
	}
	// Heading: bring back to the final course and correct for wind.
	crs := e.F.RwyHdg(p.Rwy)
	wca := 0.0
	if e.WindOK && o.GS > 80 {
		wca = math.Asin(clamp(e.WindKt*math.Sin((e.WindDir+e.F.MagVar-crs)*rad)/o.GS, -0.4, 0.4)) / rad
	}
	cut := clamp(-off*5, -30, 30)
	n := round(norm360(crs+cut+wca-e.F.MagVar), 1) % 360
	if n == 0 {
		n = 360
	}
	hd := fmt.Sprintf("%03d", n)
	old, _ := strconv.Atoi(i.turnHdg)
	switch {
	case i.turnHdg == "" || math.Abs(angDiff(float64(n), float64(old))) >= 3:
		dir := "turn right"
		if i.turnHdg != "" && angDiff(float64(n), float64(old)) < 0 || i.turnHdg == "" && angDiff(crs+cut, o.Trk) < 0 {
			dir = "turn left"
		}
		i.turnHdg = hd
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
	below := (path - h) * ft // still to fly at this level before the glidepath
	toGo := below / math.Tan(-glide*rad) * -1
	switch {
	case i.descent < 2 && toGo > 0 && (mi < 4 || o.VS < -350 && toGo < 3*nm):
		i.descent = 2 // already descending below the glidepath
	case i.descent == 0 && toGo > 1*nm+o.GS*kt*6:
	case i.descent == 0 && toGo > o.GS*kt*6:
		i.descent = 1
		l = append(l, "approaching glide path")
	case i.descent < 2 && toGo > o.GS*kt*2 && i.descent == 1:
	case i.descent < 2:
		i.descent = 2
		l = append(l, "begin descent now")
	case !i.dh && h < 260:
		i.dh = true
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
	if i.descent == 0 && len(l) == 1 && l[0] == "on course" && now.Sub(p.lastAt) < 14*time.Second {
		return // level and on course: a call now and then is enough
	}
	i.talkAt = now.Add(2500*time.Millisecond + time.Duration(len(spoken(t))*62)*time.Millisecond)
	p.greeted = true
	e.say(p, "", "", "%s", t)
}

// missed: missed approach, on the side where the terrain is safe.
func (e *Engine) missed(p *Pilot, pre string) {
	i := &p.IFR
	rad := i.App == appRadar && p.Svc != svcTower
	i.Talk, i.Fix, i.Est, i.descent, i.out = false, false, false, 0, e.Now().Add(75*time.Second)
	side := e.F.PatternSide(p.Rwy)
	h := norm360(e.F.RwyHdg(p.Rwy) + 180)
	p.Pending, p.Extend, p.touched, p.from = "", false, false, ""
	p.Phase = phInbound
	next := *p.want0("ifr", i.App)
	tail := ""
	if p.Svc == "" || rad {
		// Same position: the guidance resumes by itself.
		if e.F.CanVector(p.Rwy) {
			p.Vector, p.vecStage, p.vecAlt, p.vecHdg, p.vecAt = true, 0, e.missedAlt(p.Rwy), h, e.Now().Add(25*time.Second)
			tail = ", expect vectors for another approach"
		} else {
			i.App = ""
			tail = ", say your intentions"
		}
	} else {
		p.want = &next
		i.App = ""
		tail = ", " + e.handoff(p, svcApproach, "")
	}
	e.say(p, "goaround", p.Rwy, "%sgo around, climb %s, turn %s heading %s%s", pre, e.safeLvl(e.missedAlt(p.Rwy)), sideWord(side), e.mag(h), tail)
}

func (p *Pilot) want0(intent, app string) *Parsed {
	n := "request precision radar approach"
	if app == appILS {
		n = "request ils approach"
	}
	return &Parsed{Intent: intent, Score: 1, Request: true, Runway: p.Rwy, Norm: n}
}

// stopIFR drops the approach in progress; keep retains the flight plan.
func (p *Pilot) stopIFR(keep bool) {
	i := p.IFR
	p.IFR = IFR{}
	if keep {
		p.IFR = IFR{On: i.On, Dest: i.Dest, Level: i.Level, out: i.out}
	}
}
