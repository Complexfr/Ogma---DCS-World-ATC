package civil

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"ogma/internal/config"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/flightdata"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// Regimes runs the en-route control, civil and military.
type Regimes struct {
	*desk.Desk
	Transponder *flightdata.Transponder
	Instruments *Instruments
}

var (
	ReCode = phrase.RegexpMust(`\b[0-7]{4}\b`)
)

// Regime switches from civil to military, or changes flight rules.
func (e *Regimes) Regime(p *model.Pilot, q nlu.Parsed) {
	o, z := e.Track(p), e.Zone(p)
	if z.Old {
		e.Say(p, "", "", "unable, no civil or military radar control in this area")
		return
	}
	reg, rule := wantedRegime(p, q)
	air := o != nil && !o.Ground
	if d := model.AnyDest(q.Norm, e.F); d != nil && (d != e.F.Main() || air) {
		p.IFR.Dest = d
	}
	if o != nil && o.Ground || o == nil && p.Phase == model.PhNew {
		e.departRegime(p, q, reg, rule)
		return
	}
	if o != nil && rule == station.Visual && o.AltFt > float64(z.VfrMax)+300 {
		e.Say(p, "", "", "unable V F R above %s, descend or request I F R", e.Lvl(z.VfrMax))
		return
	}
	if p.Svc != "" && p.Svc != station.OfRegime(reg) {
		e.passRegime(p, q, reg, rule)
		return
	}
	e.startRegime(p, q, reg, rule)
}

// usualRegime is the regime of the position in contact.
func usualRegime(p *model.Pilot) string { return regimeOf(p.Svc) }

func regimeOf(svc string) string {
	if svc == station.Military {
		return station.CAM
	}
	return station.CAG
}

// wantedRegime reads the regime and the flight rules requested; what is not said does
// not change.
func wantedRegime(p *model.Pilot, q nlu.Parsed) (reg, rule string) {
	reg, rule = model.RegimeOf(q.Norm)
	if reg == "" {
		reg = p.Reg
	}
	if reg == "" {
		reg = usualRegime(p)
	}
	if rule == "" {
		if rule = p.Rule; rule == "" || rule == station.Tactical && reg == station.CAG {
			rule = station.Visual
			if p.IFR.On {
				rule = station.Instrument
			}
		}
	}
	return
}

// departRegime gives the regime on the ground: it goes with the departure clearance.
func (e *Regimes) departRegime(p *model.Pilot, q nlu.Parsed, reg, rule string) {
	p.Reg, p.Rule, p.Home = reg, rule, ""
	if rule == station.Instrument {
		e.Instruments.clearance(p, q)
		return
	}
	p.IFR.On = false
	e.Transponder.CodeFor(p)
	sq := ""
	if p.Code != "" {
		sq = ", squawk " + p.Code
		if reg == station.CAM {
			sq += e.Transponder.MilModes(p, true)
		}
	}
	z := e.Zone(p)
	e.Say(p, "clearance", "", "%s approved%s, when airborne and clear of the zone %s", z.RegimeText(reg, rule), sq, e.Contact(p, z.Station(station.OfRegime(reg)), e.ZoneFreqs(z, station.OfRegime(reg))))
}

// passRegime hands the request off to the position in charge of the regime.
func (e *Regimes) passRegime(p *model.Pilot, q nlu.Parsed, reg, rule string) {
	z, to, svc, w := e.Zone(p), geo.ZoneOf[e.F], station.OfRegime(reg), q
	if to.Old {
		e.Say(p, "", "", "unable, no civil or military radar control in this area")
		return
	}
	w.Station, w.Svc, w.Norm = nil, "", strings.ToLower(reg)+" "+map[string]string{station.Visual: "vfr", station.Instrument: "ifr", station.Tactical: "tactical"}[rule]
	if p.IFR.Dest != nil {
		w.Norm += " to " + nlu.Joined(p.IFR.Dest.Name)
	}
	if v := LevelOf(q.Norm); v > 0 {
		p.IFR.Level = v
	}
	w.Intent, w.Score, w.Request = "regime", 1, true
	p.Want = &w
	end := ""
	if p.Reg != "" && p.Reg != reg {
		end = z.RegimeText(p.Reg, p.Rule) + " terminated, "
	}
	if p.Zone != nil && p.Zone.Drawn && station.EnRoute(p.Svc) {
		p.Aside = p.Zone // the pilot prefers another service than that of the sector
	}
	e.Pass(p, desk.Charge{Zone: to, Svc: svc})
	e.Say(p, "contact", "", "roger, %s%s", end, e.Contact(p, to.Station(svc), e.ZoneFreqs(to, svc)))
}

// startRegime applies the regime to a flight in contact with the right position.
func (e *Regimes) startRegime(p *model.Pilot, q nlu.Parsed, reg, rule string) {
	o, z, old := e.Track(p), e.Zone(p), p.Rule
	p.StopIFR(true)
	p.Reg, p.Rule, p.IFR.On = reg, rule, rule == station.Instrument
	p.Phase, p.Pending, p.Vector, p.Via = model.PhEnroute, "", false, ""
	code := p.Code
	e.Transponder.CodeFor(p)
	sq := ""
	if code != p.Code && p.Code != "" {
		sq = "squawk " + p.Code + ", "
	}
	if v := LevelOf(q.Norm); v > 0 {
		p.IFR.Level = v
	}
	var tail string
	switch {
	case rule == station.Tactical:
		tail = "operate at own discretion, own separation, " + e.QnhText() + "report operations complete"
	case rule == station.Visual:
		tail = "maintain V M C, own navigation, maximum " + e.Lvl(z.VfrMax)
	case o == nil:
		tail = "no radar contact, own navigation"
	default:
		tail = e.routeText(p, o)
	}
	if old == station.Tactical && rule != station.Tactical {
		tail = "tactical phase terminated, " + tail
	}
	e.Say(p, "regime", "", "%s%s, %s%s", sq, z.RegimeText(reg, rule), tail, e.TrafficTail(p))
}

// routeText gives the direct route and the level of an IFR flight.
func (e *Regimes) routeText(p *model.Pilot, o *traffic.Track) string {
	i := &p.IFR
	if i.Level == 0 {
		i.Level = phrase.Round(math.Max(o.AltFt, 5000), 1000)
	}
	lv := "maintain "
	if x := float64(i.Level) - o.AltFt; x > 500 {
		lv = "climb "
	} else if x < -500 {
		lv = "descend own terrain separation "
	}
	if i.Dest == nil {
		return lv + e.Lvl(i.Level) + ", own navigation, say destination"
	}
	v := e.ToField(i.Dest).Sub(o.Pos)
	return fmt.Sprintf("cleared direct %s, heading %s, %s, %s%s", i.Dest.Name, e.Mag(v.Hdg()), phrase.Miles(v.Len()), lv, e.Lvl(i.Level))
}

func (e *Regimes) ToField(f *geo.Airfield) geo.Vec { return e.F.Local(f.Geo(f.Center())) }

// Enroute handles a request made to civil or military en-route control. False: the
// reply common to all stations will do.
func (e *Regimes) Enroute(p *model.Pilot, q nlu.Parsed) bool {
	o := e.Track(p)
	if o != nil && o.Ground {
		return e.notAirborne(p, q)
	}
	reg := usualRegime(p)
	dest := model.AnyDest(q.Norm, e.F)
	switch q.Intent {
	case "hello", "airborne", "inbound", "position":
		if q.Intent != "inbound" || dest == nil && p.Phase != model.PhEnroute {
			e.enrouteHello(p, q, reg)
			return true
		}
	case "ifr":
		n := " " + q.Norm + " "
		app := strings.Contains(n, "approach") || strings.Contains(n, " ils ") || strings.Contains(n, "talkdown")
		if !app {
			e.regimeAs(p, q, q.Norm+" "+strings.ToLower(reg)+" ifr")
			return true
		}
	case "opsdone", "leave", "cancelifr", "follow":
		e.enrouteChange(p, q, reg, dest)
		return true
	case "holding":
		if o != nil {
			e.Say(p, "", "", "hold at present position, right turns, maintain %s, report ready to proceed", e.Lvl(phrase.Round(o.AltFt, 500)))
			return true
		}
	case "vectors", "landing", "overhead", "initial", "final", "downwind", "base":
	default:
		return false
	}
	e.backToField(p, q, dest)
	return true
}

// notAirborne sends an aircraft still on the ground to the ground controller. False: the
// reply common to all stations will do.
func (e *Regimes) notAirborne(p *model.Pilot, q nlu.Parsed) bool {
	switch q.Intent {
	case "radiocheck", "sayagain", "wind", "altimeter", "info", "mayday", "ack", "affirm", "negative":
		return false
	}
	e.Transfer(p, station.Ground)
	e.Say(p, "contact", "", "you are on the ground, %s", e.On(p, station.Ground))
	return true
}

// regimeAs answers as if the pilot had requested a regime with these words.
func (e *Regimes) regimeAs(p *model.Pilot, q nlu.Parsed, norm string) {
	q.Norm = norm
	e.Regime(p, q)
}

// enrouteHello answers the first call, or asks for the flight rules.
func (e *Regimes) enrouteHello(p *model.Pilot, q nlu.Parsed, reg string) {
	if p.Phase == model.PhEnroute && p.Reg == reg && q.Intent != "airborne" {
		e.Say(p, "", "", "roger")
		return
	}
	if p.Reg == reg && p.Rule != "" || p.IFR.On {
		e.regimeAs(p, q, strings.ToLower(reg))
		return
	}
	seen := "identified, "
	if strings.Contains(p.Pre, "ident") {
		seen = "" // already said
	}
	if reg == station.CAM {
		e.Say(p, "", "", "%ssay V F R, I F R or tactical", seen)
	} else {
		e.Say(p, "", "", "%ssay V F R or I F R and destination", seen)
	}
}

// enrouteChange ends or changes the service given to the flight.
func (e *Regimes) enrouteChange(p *model.Pilot, q nlu.Parsed, reg string, dest *geo.Airfield) {
	switch q.Intent {
	case "opsdone":
		if dest == nil && p.Rule == station.Tactical {
			e.Say(p, "", "", "roger, operations complete, say destination and V F R or I F R")
			return
		}
		e.regimeAs(p, q, q.Norm+" ifr")
	case "leave":
		if p.Phase == model.PhLeft && !q.Request {
			return // final goodbye
		}
		p.Reg, p.Rule = "", ""
		p.Phase = model.PhLeft
		p.StopIFR(false)
		e.Say(p, "", "", "radar service terminated, %sfrequency change approved, good day", e.SquawkVFR(p))
	case "cancelifr":
		e.regimeAs(p, q, strings.ToLower(reg)+" vfr")
	case "follow":
		e.Say(p, "", "", "traffic service, %sreport leaving the frequency%s", e.QnhText(), e.TrafficTail(p))
	}
}

// backToField hands off to the approach of the airfield where the flight returns.
func (e *Regimes) backToField(p *model.Pilot, q nlu.Parsed, dest *geo.Airfield) {
	f := dest
	if f == nil {
		f = p.IFR.Dest
	}
	if f == nil {
		f = e.F
	}
	w := q
	w.Station, w.Svc = nil, ""
	w.Norm = strings.TrimSpace(strings.ReplaceAll(" "+w.Norm+" ", " "+nlu.Joined(f.Name)+" ", " "))
	p.Want = &w
	e.toApproach(p, f, "")
}

// toApproach hands an en-route flight over to an airfield's approach.
func (e *Regimes) toApproach(p *model.Pilot, f *geo.Airfield, pre string) {
	p.IFR.Dest = f
	e.Transfer(p, station.Approach)
	e.Say(p, "contact", "", "%s%s", pre, e.Contact(p, f.Name+" Approach", f.Freqs(station.Approach)))
}

// border announces the change of zone to a flight about to leave the present one. True if it
// did. The same call is made again if the pilot crosses without changing frequency.
func (e *Regimes) border(p *model.Pilot, o *traffic.Track) bool {
	if p.Zone == nil || !station.EnRoute(p.Svc) {
		return false
	}
	to, left, ok := e.Ahead(p, o)
	if !ok || p.Sent != "" && (p.Next != to.Zone || left > 0) {
		p.Border = time.Time{}
		return false
	}
	if p.Border.IsZero() {
		p.Border = e.Now()
	}
	if e.Now().Sub(p.Border) < config.Enroute.BorderHeld || !e.Once(p, "border", config.Enroute.BorderEvery) {
		return false
	}
	name, verb := e.Station(p, p.Svc), "leaving"
	if to.Zone.Drawn {
		name, verb = to.Zone.Station(to.Svc), "entering"
	}
	where := verb + " " + name + " airspace"
	if left > 0 {
		where += " in " + phrase.Miles(left)
	}
	if to.Zone.Old { // nobody controls beyond
		p.Phase, p.Zone = model.PhLeft, nil
		p.StopIFR(false)
		e.Say(p, "", "", "%s, resume own navigation, frequency change approved, good day", where)
		return true
	}
	p.XP.Ided = false
	p.Reg = regimeOf(to.Svc)
	p.Want = &nlu.Parsed{Intent: "regime", Score: 1, Request: true, Norm: strings.ToLower(p.Reg)}
	e.Pass(p, to)
	e.Say(p, "contact", "", "%s, %s, good day", where, e.Contact(p, to.Zone.Station(to.Svc), e.ZoneFreqs(to.Zone, to.Svc)))
	return true
}

// RouteWatch follows an en-route flight.
func (e *Regimes) RouteWatch(p *model.Pilot, o *traffic.Track, quiet bool) {
	if !quiet || !station.EnRoute(p.Svc) && p.Svc != "" {
		return
	}
	if e.border(p, o) {
		return
	}
	z := e.Zone(p)
	if p.Rule == station.Visual && o.AltFt > float64(z.VfrMax)+500 && e.Once(p, "fl195", config.Enroute.CeilingEvery) {
		e.Say(p, "", "", "maximum %s for V F R, descend or request I F R", e.Lvl(z.VfrMax))
		return
	}
	d := p.IFR.Dest
	if p.Rule != station.Instrument || d == nil || p.Sent == station.Approach {
		return
	}
	v := e.ToField(d).Sub(o.Pos)
	if v.Len() < config.Enroute.ArrivalFrom && math.Abs(geo.AngDiff(o.Trk, v.Hdg())) < 100 && e.Once(p, "arrivée", config.Enroute.ArrivalEvery) {
		if p.Svc == "" {
			return
		}
		p.Want = &nlu.Parsed{Intent: "ifr", Score: 1, Request: true, Norm: "request approach"}
		e.toApproach(p, d, "")
	}
}

// SquawkVFR gives the common code back to a flight leaving radar service. Nothing to say to a pilot
// who already has one.
func (e *Regimes) SquawkVFR(p *model.Pilot) string {
	p.CodeBy = ""
	if e.Transponder.NoXP(p) {
		p.Code = ""
		return ""
	}
	if p.CodeV && e.Zone(p).IsVfrCode(p.Code) {
		return ""
	}
	p.Code, p.CodeV = e.Zone(p).VfrCode(e.Transponder.Alt(p)), true
	return "squawk " + p.Code + ", "
}

// Identify: true if ATC must first identify the pilot by transponder.
func (e *Regimes) Identify(p *model.Pilot, q nlu.Parsed) bool {
	o := e.Track(p)
	if o == nil || e.Zone(p).Old || o.Ground || !slices.Contains([]string{station.Approach, station.Civil, station.Military}, p.Svc) {
		return false
	}
	switch q.Intent {
	case "ifr", "vectors", "hello", "airborne", "inbound", "overhead", "landing", "level", "holding", "follow", "crossing", "position":
	case "regime":
		if r, _ := model.RegimeOf(q.Norm); r != "" && station.OfRegime(r) != p.Svc {
			return false // they change frequency right away
		}
	default:
		return false
	}
	// New unit: new code and new identification.
	org := e.Transponder.Org(p)
	if p.CodeBy != org {
		p.XP, p.Code, p.CodeV = model.XPDR{}, "", false
	}
	if e.Transponder.NoXP(p) {
		if p.CodeBy != org {
			p.CodeBy, p.Pre = org, p.Pre+"identified by position, "
		}
		return false
	}
	if p.XP.Ided {
		return false
	}
	now := e.Now()
	sq, mil := "", ""
	if p.Code == "" {
		p.Code, p.CodeV, p.CodeBy = p.Squawk(), false, org
		sq = "squawk " + p.Code
		if p.Svc == station.Military {
			mil = e.Transponder.MilModes(p, false)
		}
	}
	if e.Density(p, o) == desk.DenLight {
		p.XP = model.XPDR{Ided: true, Check: now.Add(config.Transponder.FirstCheck)}
		if sq != "" {
			p.Pre += sq + mil + ", "
		}
		return false
	}
	if sq == "" {
		sq = "squawk"
	}
	n := q
	p.XP = model.XPDR{Wait: true, Next: &n, At: now}
	e.Say(p, "squawk", "", "%s ident%s", sq, mil)
	return true
}

// XPOn: SRS is currently sending the transponder state.
func (e *Regimes) XPOn() bool { return e.Now().Sub(e.Transponder.XPAt) < config.Transponder.Fresh }

// SetXP receives the transponder state: mode 3 code (negative if off) and ident.
func (e *Regimes) SetXP(code int, ident bool) {
	e.Transponder.XPCode, e.Transponder.XPAt = code, e.Now()
	if ident {
		e.Transponder.XPIdent = e.Now()
	}
}

// WantXP tells whether it is useful to read the transponder now.
func (e *Regimes) WantXP() bool {
	for _, p := range e.Pilots {
		if p.XP.Wait || !p.XP.Check.IsZero() {
			return true
		}
	}
	// A 3-second look every 30: codes 7700, 7600 and 7500.
	p, o := e.Pilots["own"], e.Tr.Own
	return p != nil && p.Contacted && o != nil && !o.Ground && e.Now().Unix()%30 < 3
}
