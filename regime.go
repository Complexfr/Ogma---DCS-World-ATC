package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// En-route units and flight regimes. In France: CAG (civil, V or I) and CAM
// (military, V, I or T). In English: GAT and OAT.
const (
	svcCivil    = "control"
	svcMilitary = "military"

	phEnroute = "enroute"

	regCAG = "CAG"
	regCAM = "CAM"
)

func routeSvc(svc string) bool { return svc == svcCivil || svc == svcMilitary }

// routeStation recognises "Rostov Control", "Kingpin" or "Military" at the start.
func routeStation(t []string, f *Airfield) ([]string, string) {
	best, svc, used := 0.42, "", 0
	for _, z := range zones {
		if z.Map != f.Map || z.Old {
			continue
		}
		for _, v := range []string{svcCivil, svcMilitary} {
			w := strings.Fields(strings.ToLower(z.station(v)))
			last := w[len(w)-1]
			for n := 1; n <= 4 && n <= len(t); n++ {
				if len(w) == 1 { // callsign alone, like "Kingpin"
					if g := nameGap(strings.Join(t[:n], ""), last); n < 3 && g < min(best, 0.3) {
						best, svc, used = g, v, n
					}
					continue
				}
				end := t[n-1]
				if end == "centre" {
					end = "center"
				}
				if n < 2 || end != last && !(end == "control" && (last == "radar" || last == "center")) || n < len(t) && t[n] == "zone" {
					continue
				}
				if g := nameGap(strings.Join(t[:n-1], ""), strings.Join(w[:len(w)-1], "")); g < best {
					best, svc, used = g, v, n
				}
			}
		}
	}
	if svc != "" {
		return t[used:], svc
	}
	if len(t) > 1 && t[0] == "military" && t[1] != "zone" {
		if t[1] == "control" {
			return t[2:], svcMilitary
		}
		return t[1:], svcMilitary
	}
	if len(t) > 1 && t[0] == "civil" && (t[1] == "control" || t[1] == "radar") {
		return t[2:], svcCivil
	}
	return t, ""
}

var (
	reCAM  = regexpMust(`\b(cam|oat|military|tactical|operational|operations air)\b`)
	reCAG  = regexpMust(`\b(cag|gat|civil|civilian|general air traffic)\b`)
	reTac  = regexpMust(`\b(tactical|tactic|tango|(cam|oat) t)\b`)
	reInst = regexpMust(`\b(ifr|instrument|instruments|india|(cam|oat|cag|gat) i)\b`)
	reVis  = regexpMust(`\b(vfr|visual|victor|(cam|oat|cag|gat) v)\b`)
	reCode = regexpMust(`\b[0-7]{4}\b`)
)

// regimeOf reads the requested regime and flight rules.
func regimeOf(n string) (reg, rule string) {
	switch {
	case reCAG.MatchString(n) && !strings.Contains(n, "cancel cag") && !strings.Contains(n, "leaving cag"):
		reg = regCAG
	case reCAM.MatchString(n):
		reg = regCAM
	}
	switch {
	case reTac.MatchString(n) && reg != regCAG:
		reg, rule = regCAM, "T"
	case reInst.MatchString(n):
		rule = "I"
	case reVis.MatchString(n):
		rule = "V"
	}
	return
}

func regimeSvc(reg string) string {
	if reg == regCAM {
		return svcMilitary
	}
	return svcCivil
}

// regime switches from civil to military, or changes flight rules.
func (e *Engine) regime(p *Pilot, q Parsed) {
	o, z := e.track(p), e.zone(p)
	if z.Old {
		e.say(p, "", "", "unable, no civil or military radar control in this area")
		return
	}
	reg, rule := regimeOf(q.Norm)
	if reg == "" {
		reg = p.Reg
	}
	if reg == "" {
		reg = regCAG
		if p.Svc == svcMilitary {
			reg = regCAM
		}
	}
	if rule == "" {
		if rule = p.Rule; rule == "" || rule == "T" && reg == regCAG {
			rule = "V"
			if p.IFR.On {
				rule = "I"
			}
		}
	}
	air := o != nil && !o.Ground
	if d := anyDest(q.Norm, e.F); d != nil && (d != e.F.main() || air) {
		p.IFR.Dest = d
	}
	if o != nil && o.Ground || o == nil && p.Phase == phNew {
		// On the ground, the regime goes with the departure clearance.
		p.Reg, p.Rule = reg, rule
		if rule == "I" {
			e.clearance(p, q)
			return
		}
		p.IFR.On = false
		e.codeFor(p)
		sq := ""
		if p.Code != "" {
			sq = ", squawk " + p.Code
			if reg == regCAM {
				sq += e.milModes(p, true)
			}
		}
		e.say(p, "clearance", "", "%s approved%s, when airborne and clear of the zone %s", z.regimeText(reg, rule), sq, e.contact(p, z.station(regimeSvc(reg)), e.zoneFreqs(z, regimeSvc(reg))))
		return
	}
	if o != nil && rule == "V" && o.AltFt > float64(z.VFRMax)+300 {
		e.say(p, "", "", "unable V F R above %s, descend or request I F R", e.lvl(z.VFRMax))
		return
	}
	if svc := regimeSvc(reg); p.Svc != "" && p.Svc != svc {
		w := q
		w.Station, w.Svc, w.Norm = nil, "", strings.ToLower(reg)+" "+map[string]string{"V": "vfr", "I": "ifr", "T": "tactical"}[rule]
		if p.IFR.Dest != nil {
			w.Norm += " to " + joined(p.IFR.Dest.Name)
		}
		if v := levelOf(q.Norm); v > 0 {
			p.IFR.Level = v
		}
		w.Intent, w.Score, w.Request = "regime", 1, true
		p.want = &w
		end := ""
		if p.Reg != "" && p.Reg != reg {
			end = z.regimeText(p.Reg, p.Rule) + " terminated, "
		}
		p.Zone = zoneOf[e.F]
		e.transfer(p, svc)
		e.say(p, "contact", "", "roger, %s%s", end, e.contact(p, p.Zone.station(svc), e.zoneFreqs(p.Zone, svc)))
		return
	}
	old := p.Rule
	p.stopIFR(true)
	p.Reg, p.Rule, p.IFR.On = reg, rule, rule == "I"
	p.Phase, p.Pending, p.Vector, p.via = phEnroute, "", false, ""
	code := p.Code
	e.codeFor(p)
	sq := ""
	if code != p.Code && p.Code != "" {
		sq = "squawk " + p.Code + ", "
	}
	if v := levelOf(q.Norm); v > 0 {
		p.IFR.Level = v
	}
	var tail string
	switch {
	case rule == "T":
		tail = "operate at own discretion, own separation, " + e.qnhText() + "report operations complete"
	case rule == "V":
		tail = "maintain V M C, own navigation, maximum " + e.lvl(z.VFRMax)
	case o == nil:
		tail = "no radar contact, own navigation"
	default:
		tail = e.routeText(p, o)
	}
	if old == "T" && rule != "T" {
		tail = "tactical phase terminated, " + tail
	}
	e.say(p, "regime", "", "%s%s, %s%s", sq, z.regimeText(reg, rule), tail, e.trafficTail(p))
}

// routeText gives the direct route and the level of an IFR flight.
func (e *Engine) routeText(p *Pilot, o *Track) string {
	i := &p.IFR
	if i.Level == 0 {
		i.Level = round(math.Max(o.AltFt, 5000), 1000)
	}
	lv := "maintain "
	if x := float64(i.Level) - o.AltFt; x > 500 {
		lv = "climb "
	} else if x < -500 {
		lv = "descend own terrain separation "
	}
	if i.Dest == nil {
		return lv + e.lvl(i.Level) + ", own navigation, say destination"
	}
	v := e.toField(i.Dest).Sub(o.Pos)
	return fmt.Sprintf("cleared direct %s, heading %s, %s, %s%s", i.Dest.Name, e.mag(v.Hdg()), miles(v.Len()), lv, e.lvl(i.Level))
}

func (e *Engine) toField(f *Airfield) Vec { return e.F.Local(f.Geo(f.Center())) }

// enroute handles a request made to civil or military en-route control. False: the
// reply common to all stations will do.
func (e *Engine) enroute(p *Pilot, q Parsed) bool {
	o := e.track(p)
	if o != nil && o.Ground {
		switch q.Intent {
		case "radiocheck", "sayagain", "wind", "altimeter", "info", "mayday", "ack", "affirm", "negative":
			return false
		}
		e.transfer(p, svcGround)
		e.say(p, "contact", "", "you are on the ground, %s", e.on(p, svcGround))
		return true
	}
	reg := regCAG
	if p.Svc == svcMilitary {
		reg = regCAM
	}
	dest := anyDest(q.Norm, e.F)
	switch q.Intent {
	case "hello", "airborne", "inbound", "position":
		if q.Intent == "inbound" && (dest != nil || p.Phase == phEnroute) {
			break
		}
		if p.Phase == phEnroute && p.Reg == reg {
			if q.Intent != "airborne" {
				e.say(p, "", "", "roger")
				return true
			}
		}
		if p.Reg == reg && p.Rule != "" || p.IFR.On {
			q.Norm = strings.ToLower(reg)
			e.regime(p, q)
			return true
		}
		seen := "identified, "
		if strings.Contains(p.pre, "ident") {
			seen = "" // already said
		}
		if reg == regCAM {
			e.say(p, "", "", "%ssay V F R, I F R or tactical", seen)
		} else {
			e.say(p, "", "", "%ssay V F R or I F R and destination", seen)
		}
		return true
	case "ifr":
		n := " " + q.Norm + " "
		app := strings.Contains(n, "approach") || strings.Contains(n, " ils ") || strings.Contains(n, "talkdown")
		if !app {
			q.Norm += " " + strings.ToLower(reg) + " ifr"
			e.regime(p, q)
			return true
		}
	case "opsdone":
		if dest == nil && p.Rule == "T" {
			e.say(p, "", "", "roger, operations complete, say destination and V F R or I F R")
			return true
		}
		q.Norm += " ifr"
		e.regime(p, q)
		return true
	case "leave":
		p.Reg, p.Rule = "", ""
		p.Phase = phLeft
		p.stopIFR(false)
		e.say(p, "", "", "radar service terminated, %sfrequency change approved, good day", e.squawkVFR(p))
		return true
	case "cancelifr":
		q.Norm = strings.ToLower(reg) + " vfr"
		e.regime(p, q)
		return true
	case "follow":
		e.say(p, "", "", "traffic service, %sreport leaving the frequency%s", e.qnhText(), e.trafficTail(p))
		return true
	case "holding":
		if o != nil {
			e.say(p, "", "", "hold at present position, right turns, maintain %s, report ready to proceed", e.lvl(round(o.AltFt, 500)))
			return true
		}
	case "vectors", "landing", "overhead", "initial", "final", "downwind", "base":
	default:
		return false
	}
	// Return to an airfield: approach takes over.
	f := dest
	if f == nil {
		f = p.IFR.Dest
	}
	if f == nil {
		f = e.F
	}
	w := q
	w.Station, w.Svc = nil, ""
	w.Norm = strings.TrimSpace(strings.ReplaceAll(" "+w.Norm+" ", " "+joined(f.Name)+" ", " "))
	p.want = &w
	e.toApproach(p, f, "")
	return true
}

// toApproach hands an en-route flight over to an airfield's approach.
func (e *Engine) toApproach(p *Pilot, f *Airfield, pre string) {
	p.IFR.Dest = f
	e.transfer(p, svcApproach)
	e.say(p, "contact", "", "%s%s", pre, e.contact(p, f.Name+" Approach", f.Freqs(svcApproach)))
}

// routeWatch follows an en-route flight.
func (e *Engine) routeWatch(p *Pilot, o *Track, quiet bool) {
	if !quiet || !routeSvc(p.Svc) && p.Svc != "" {
		return
	}
	z := zoneOf[e.F]
	if p.Zone != nil && z != p.Zone && !z.Old && p.sent == "" && routeSvc(p.Svc) && e.once(p, "frontière", 2*time.Minute) {
		// The pilot has moved into the neighbouring region.
		p.Zone, p.XP.Ided = z, false
		p.want = &Parsed{Intent: "regime", Score: 1, Request: true, Norm: strings.ToLower(p.Reg)}
		e.transfer(p, p.Svc)
		p.newZone = true
		e.say(p, "contact", "", "%s, good day", e.contact(p, z.station(p.Svc), e.zoneFreqs(z, p.Svc)))
		return
	}
	z = e.zone(p)
	if p.Rule == "V" && o.AltFt > float64(z.VFRMax)+500 && e.once(p, "fl195", 3*time.Minute) {
		e.say(p, "", "", "maximum %s for V F R, descend or request I F R", e.lvl(z.VFRMax))
		return
	}
	d := p.IFR.Dest
	if p.Rule != "I" || d == nil || p.sent == svcApproach {
		return
	}
	v := e.toField(d).Sub(o.Pos)
	if v.Len() < 35*nm && math.Abs(angDiff(o.Trk, v.Hdg())) < 100 && e.once(p, "arrivée", 3*time.Minute) {
		if p.Svc == "" {
			return
		}
		p.want = &Parsed{Intent: "ifr", Score: 1, Request: true, Norm: "request approach"}
		e.toApproach(p, d, "")
	}
}

// ---- Transponder -----------------------------------------------------------

func (e *Engine) alt(p *Pilot) float64 {
	if o := e.track(p); o != nil {
		return o.AltFt
	}
	return 0
}

// squawkVFR gives the common code back to a flight leaving radar service.
func (e *Engine) squawkVFR(p *Pilot) string {
	p.CodeBy = ""
	if e.noXP(p) {
		p.Code = ""
		return ""
	}
	p.Code, p.CodeV = e.zone(p).vfrCode(e.alt(p)), true
	return "squawk " + p.Code + ", "
}

// codeFor returns the code for the regime: common for VFR, individual otherwise.
func (e *Engine) codeFor(p *Pilot) {
	z := e.zone(p)
	switch {
	case e.noXP(p):
		p.Code = ""
	case routeSvc(p.Svc) && p.CodeBy == e.org(p) && p.Code != "" && !p.CodeV: // given on first contact
	case p.Rule == "V":
		if !p.CodeV {
			p.Code, p.CodeV, p.CodeBy = z.vfrCode(e.alt(p)), true, e.org(p)
		}
	case p.CodeV || p.Code == "":
		p.Code, p.CodeV, p.CodeBy = p.squawk(), false, e.org(p)
	}
}

// Traffic density around the aircraft.
const (
	denLight = iota
	denMedium
	denHeavy
)

func (e *Engine) density(p *Pilot, o *Track) int {
	if !e.Tr.SeesOthers {
		return denLight // positions unavailable: it is considered alone
	}
	n := 0
	for _, t := range e.others(p) {
		if t.Ground {
			continue
		}
		switch d := t.Pos.Sub(o.Pos).Len(); {
		case d < 5*nm:
			n += 3 // two close echoes are easily confused
		case d < 40*nm:
			n++
		}
	}
	switch {
	case n >= 8:
		return denHeavy
	case n >= 3:
		return denMedium
	}
	return denLight
}

// XPDR tracks a pilot's transponder.
type XPDR struct {
	Ided  bool    // identified
	Wait  bool    // ident requested, not seen yet
	Next  *Parsed // request to resume after identification
	At    time.Time
	Tries int
	Check time.Time // check the displayed code after this time
}

// identify: true if ATC must first identify the pilot by transponder.
func (e *Engine) identify(p *Pilot, q Parsed) bool {
	o := e.track(p)
	if o == nil || e.zone(p).Old || o.Ground || !(p.Svc == svcApproach || routeSvc(p.Svc)) {
		return false
	}
	switch q.Intent {
	case "ifr", "vectors", "hello", "airborne", "inbound", "overhead", "landing", "level", "holding", "follow", "crossing", "position":
	case "regime":
		if r, _ := regimeOf(q.Norm); r != "" && regimeSvc(r) != p.Svc {
			return false // they change frequency right away
		}
	default:
		return false
	}
	// New unit: new code and new identification.
	org := e.org(p)
	if p.CodeBy != org {
		p.XP, p.Code, p.CodeV = XPDR{}, "", false
	}
	if e.noXP(p) {
		if p.CodeBy != org {
			p.CodeBy, p.pre = org, p.pre+"identified by position, "
		}
		return false
	}
	if p.XP.Ided {
		return false
	}
	now := e.Now()
	sq, mil := "", ""
	if p.Code == "" {
		p.Code, p.CodeV, p.CodeBy = p.squawk(), false, org
		sq = "squawk " + p.Code
		if p.Svc == svcMilitary {
			mil = e.milModes(p, false)
		}
	}
	if e.density(p, o) == denLight {
		p.XP = XPDR{Ided: true, Check: now.Add(25 * time.Second)}
		if sq != "" {
			p.pre += sq + mil + ", "
		}
		return false
	}
	if sq == "" {
		sq = "squawk"
	}
	n := q
	p.XP = XPDR{Wait: true, Next: &n, At: now}
	e.say(p, "squawk", "", "%s ident%s", sq, mil)
	return true
}

// identDone: the ident is seen or announced, the pending request resumes.
func (e *Engine) identDone(p *Pilot) {
	n := p.XP.Next
	p.XP = XPDR{Ided: true, Check: e.Now().Add(20 * time.Second)}
	if n == nil {
		e.say(p, "", "", "ident observed, identified")
		return
	}
	p.pre = "ident observed, "
	e.route(p, *n)
	p.pre = ""
}

// squawking handles what the pilot says about their transponder.
func (e *Engine) squawking(p *Pilot, q Parsed) {
	if e.zone(p).Old {
		e.say(p, "", "", "negative transponder in this area")
		return
	}
	if e.noXP(p) {
		e.say(p, "", "", "roger, negative transponder, identified by position")
		return
	}
	q.Norm = reModeSaid.ReplaceAllString(strings.ReplaceAll(q.Norm, "mode 3 ", ""), "") // only mode 3 is compared here
	if q.Request && !strings.Contains(q.Norm, "ident") || p.Code == "" {
		o := e.track(p)
		if p.Code == "" {
			p.Code = p.squawk()
		}
		if o != nil && o.Ground {
			e.say(p, "", "", "squawk %s when airborne", p.Code)
			return
		}
		e.say(p, "squawk", "", "squawk %s", p.Code)
		return
	}
	said := ""
	if d := reNonNum.ReplaceAllString(q.Norm, ""); len(d) == 4 {
		said = d
	} else if m := reSaidCode.FindStringSubmatch(q.Norm); m != nil {
		said = m[1] // not the QNH from the same phrase
	} else if m := reCode.FindString(q.Norm); m != "" {
		said = m
	}
	if said != "" && said != p.Code && said != "7700" && said != "7600" {
		e.say(p, "squawk", "", "negative, squawk %s", p.Code)
		return
	}
	if p.XP.Wait && (strings.Contains(q.Norm, "ident") || said == p.Code || strings.Contains(q.Norm, "squawk")) {
		if e.XPOn() && e.XPIdent.Before(p.XP.At) {
			return // SRS will tell whether the ident is really sent
		}
		e.identDone(p)
	}
}

// XPOn: SRS is currently sending the transponder state.
func (e *Engine) XPOn() bool { return e.Now().Sub(e.XPAt) < 4*time.Second }

// SetXP receives the transponder state: mode 3 code (negative if off) and ident.
func (e *Engine) SetXP(code int, ident bool) {
	e.XPCode, e.XPAt = code, e.Now()
	if ident {
		e.XPIdent = e.Now()
	}
}

// WantXP tells whether it is useful to read the transponder now.
func (e *Engine) WantXP() bool {
	for _, p := range e.Pilots {
		if p.XP.Wait || !p.XP.Check.IsZero() {
			return true
		}
	}
	// A 3-second look every 30: codes 7700, 7600 and 7500.
	p, o := e.Pilots["own"], e.Tr.Own
	return p != nil && p.contacted && o != nil && !o.Ground && e.Now().Unix()%30 < 3
}

// xpWatch waits for the ident, checks the code and asks for the ident again in dense traffic.
func (e *Engine) xpWatch(p *Pilot, o *Track, quiet bool) {
	now, x := e.Now(), &p.XP
	if o.Ground || p.Phase == phLeft || e.noXP(p) {
		p.XP = XPDR{}
		return
	}
	if p.IFR.Talk {
		return
	}
	if x.Wait {
		switch {
		case x.Next == nil && p.Phase == phCleared:
			x.Wait, x.Ided = false, true // on final: do not disturb any more
		case !e.XPIdent.Before(x.At) && !e.XPIdent.IsZero():
			if quiet || now.Sub(p.lastAt) > 3*time.Second {
				e.identDone(p)
			}
		case now.Sub(x.At) < 30*time.Second || !quiet:
		case x.Tries == 0:
			x.Tries, x.At = 1, now
			e.say(p, "squawk", "", "ident not observed, squawk %s ident", p.Code)
		default:
			n := x.Next
			*x = XPDR{Ided: true}
			if n != nil {
				p.pre = "negative ident, identified by position, "
				e.route(p, *n)
				p.pre = ""
			} else {
				e.say(p, "", "", "identified by position")
			}
		}
		return
	}
	if !x.Check.IsZero() && now.After(x.Check) && quiet {
		x.Check = time.Time{}
		if e.XPOn() && x.Tries < 2 && p.Code != "" {
			want, _ := strconv.Atoi(p.Code)
			switch {
			case e.XPCode < 0:
				x.Tries, x.Check = x.Tries+1, now.Add(40*time.Second)
				e.say(p, "squawk", "", "transponder not observed, squawk %s", p.Code)
			case e.XPCode == 7700 || e.XPCode == 7600 || e.XPCode == 7500:
			case e.XPCode != want:
				x.Tries, x.Check = x.Tries+1, now.Add(40*time.Second)
				e.say(p, "squawk", "", "confirm squawking %s, I read %04d", p.Code, e.XPCode)
			default:
				e.checkModes(p, o)
			}
		}
		return
	}
	// Dense traffic and an aircraft close by: new identification, at least five minutes apart.
	if x.Ided && quiet && (p.Svc == svcApproach || routeSvc(p.Svc)) && p.IFR.App == "" && !p.Vector && p.Phase != phPattern && p.Phase != phCleared && p.Rule != "T" && e.density(p, o) == denHeavy && now.Sub(p.lastAt) > 40*time.Second && e.once(p, "ident", 5*time.Minute) {
		x.Ided, x.Wait, x.At, x.Tries, x.Next = false, true, now, 0, nil
		e.say(p, "squawk", "", "squawk ident")
	}
}
