package main

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
)

// Positions de contrôle : chacune n'écoute que sa fréquence.
const (
	svcGround   = "ground"
	svcTower    = "tower"
	svcApproach = "approach"
)

var svcNames = map[string]string{svcGround: "Ground", svcTower: "Tower", svcApproach: "Approach"}

// DCS ne donne qu'une fréquence par terrain et par bande : c'est celle de la
// tour. Le sol et l'approche s'en déduisent par un décalage fixe.
var svcShift = map[string]float64{svcTower: 0, svcGround: 0.2, svcApproach: 0.4}

// Freqs donne les fréquences d'une position, en MHz : VHF, UHF, puis FM.
func (a *Airfield) Freqs(svc string) []float64 {
	var l []float64
	for _, f := range a.Tower {
		f += svcShift[svc]
		if math.Abs(f-121.5) < 0.05 || math.Abs(f-243) < 0.05 {
			f += 0.1 // jamais sur une fréquence de détresse
		}
		l = append(l, math.Round(f*1000)/1000)
	}
	return l
}

// FreqText donne la fréquence principale, telle qu'on la dit à la radio.
func (a *Airfield) FreqText(svc string) string {
	s := strings.TrimRight(fmt.Sprintf("%.3f", a.Freqs(svc)[0]), "0")
	if strings.HasSuffix(s, ".") {
		s += "0"
	}
	return s
}

// Heard est une position qui entend le pilote.
type Heard struct {
	F    *Airfield
	Svc  string
	Zone *Zone // organisme en route seulement
}

// listeners cherche les positions à portée qui écoutent l'une des fréquences,
// le terrain actif d'abord, puis du plus proche au plus éloigné.
func (e *Engine) listeners(tuned []float64) []Heard {
	var l []Heard
	try := func(f *Airfield) {
		for _, svc := range []string{svcTower, svcGround, svcApproach} {
			for _, x := range f.Freqs(svc) {
				for _, t := range tuned {
					if math.Abs(x-t) < 0.012 {
						l = append(l, Heard{f, svc, nil})
						goto next
					}
				}
			}
		next:
		}
	}
	for _, z := range zones {
		for _, svc := range []string{svcCivil, svcMilitary} {
			if z.Map == e.F.Map && slices.ContainsFunc(e.zoneFreqs(z, svc), func(x float64) bool {
				return slices.ContainsFunc(tuned, func(t float64) bool { return math.Abs(x-t) < 0.012 })
			}) {
				l = append(l, Heard{e.F, svc, z})
			}
		}
	}
	if svc := e.sideListener(tuned); svc != "" {
		l = append(l, Heard{e.F, svc, nil})
	}
	try(e.F)
	if len(l) > 0 {
		return l
	}
	best, bd := []Heard(nil), 150*nm
	for _, f := range fields {
		if f == e.F.main() || f.Map != e.F.Map || !e.called(f) {
			continue
		}
		d := f.Local(e.F.Lat, e.F.Lon).Len()
		if o := e.Tr.Own; o != nil {
			d = f.Local(e.F.Geo(o.Pos)).Len()
			if o.Ground && d > 15*nm { // au sol, un terrain lointain n'est qu'une coïncidence de fréquence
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

var reSvcWord = regexp.MustCompile(`(?i)\b(?:ground|tower|approach)\b`)

// Receive traite une transmission faite sur des fréquences précises. Renvoie
// une explication si personne n'a pu l'entendre.
func (e *Engine) Receive(p *Pilot, text string, tuned []float64) string {
	e.onAir = true
	l := e.listeners(tuned)
	if len(l) == 0 {
		return e.deaf(tuned)
	}
	if len(l) == 1 && sideSvc(l[0].Svc) {
		return e.HearSide(l[0].Svc, text)
	}
	q := parse(text, p.accepted(), e.prior(p), e.F)
	pick := -1
	if svc := e.addressed(text); svc != "" { // plusieurs radios écoutées : le nom appelé décide
		for _, h := range l {
			if h.Svc == svc {
				return e.HearSide(svc, text)
			}
		}
	}
	for i, h := range l {
		if q.Station != nil && q.Station != h.F.main() || q.Svc != "" && q.Svc != h.Svc {
			continue
		}
		if pick < 0 || h.Svc == p.Svc || p.Svc == "" && h.Svc == e.need(p, q) {
			pick = i
		}
	}
	if pick < 0 && q.Station != nil && q.Svc != "" && !strings.Contains(plainText(text), plainText(q.Station.Name)) {
		// Nom mal entendu, rapproché d'un autre terrain : la fréquence tranche.
		for i, h := range l {
			at := reSvcWord.FindStringIndex(text)
			if h.Svc == q.Svc && at != nil && at[0] < 24 {
				pick, text = i, h.F.main().Name+" "+text[at[0]:]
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
			svc = svcTower
		}
		name, freq := f.Name+" "+svcNames[svc], ""
		if routeSvc(svc) {
			z := zoneOf[f]
			if z.Old {
				return "aucun contrôle en route sur ce théâtre"
			}
			name, freq = z.station(svc), mhz(z.freqs(svc)[:1])
		} else {
			freq = f.FreqText(svc)
		}
		return fmt.Sprintf("%s est sur %s, tu émets sur %s", name, freq, mhz(tuned))
	}
	h := l[pick]
	if sideSvc(h.Svc) {
		return e.HearSide(h.Svc, text)
	}
	if h.F != e.F {
		e.SetField(h.F)
		p = e.Pilot(p.ID, p.Callsign)
	}
	if !e.inReach(h.Svc) {
		return tooFar
	}
	if h.Zone != nil && routeSvc(p.Svc) && (p.Zone != h.Zone || p.newZone) {
		p.greeted = false
	}
	if h.Zone != nil {
		p.Zone = h.Zone
	}
	if p.Svc == h.Svc && p.newZone {
		p.newZone, p.sent, p.new, p.lastKind, p.confirm = false, "", true, "", nil
	}
	if p.Svc != h.Svc {
		p.newZone = false
		if o := e.track(p); o != nil && p.XP.Ided && e.density(p, o) == denHeavy {
			p.XP.Ided = false // trafic dense : chaque organisme identifie lui-même
		}
		if p.XP.Wait {
			p.XP = XPDR{}
		}
		from := ""
		if p.sent == h.Svc {
			from = p.Svc
		}
		p.Svc, p.greeted, p.lastKind, p.lastRwy, p.confirm = h.Svc, false, "", "", nil
		p.from, p.sent, p.new = from, "", true
		if from == "" {
			p.want = nil
		}
	}
	e.weakNote(p, p.Svc)
	e.Hear(p, text)
	return ""
}

func mhz(l []float64) string {
	var o []string
	for _, f := range l {
		o = append(o, fmt.Sprintf("%.3f", f))
	}
	return strings.Join(o, " et ")
}

// need dit quelle position traite une demande, ou "" si toutes le peuvent.
func (e *Engine) need(p *Pilot, q Parsed) string {
	o := e.track(p)
	ground := o != nil && o.Ground || o == nil && (p.Phase == phNew || p.Phase == phStart || p.Phase == phTaxi || p.Phase == phHold || p.Phase == phRollout)
	parked := ground && (p.Phase == phNew || p.Phase == phStart) && (o == nil || !o.onRunway(e.F) && o.Pos.Sub(e.holdPos(p, p.dep(e))).Len() > 150)
	far := 0.0
	if o != nil {
		far = o.Pos.Sub(e.F.Center()).Len()
	}
	switch q.Intent {
	case "regime":
		if ground {
			return svcGround
		}
		return ""
	case "local":
		if q.LocalRec && far > 20*nm {
			return svcApproach
		}
		if parked && !q.LocalRec && strings.Contains(q.Norm, "taxi") {
			return svcGround
		}
		return ""
	case "startup", "taxi", "taxiback", "vacated", "progressive":
		if ground {
			return svcGround
		}
	case "ready", "lineup", "takeoff":
		if parked {
			return svcGround
		}
		return svcTower
	case "circuits":
		if parked || p.Phase == phTaxi {
			return svcGround
		}
		return svcTower
	case "cancel", "downwind", "base", "final", "initial", "break", "goaround":
		if p.IFR.App != "" && p.Svc == svcApproach {
			return ""
		}
		return svcTower
	case "ifr", "cancelifr":
		if ground {
			return svcGround
		}
		if q.Intent == "ifr" {
			return svcApproach
		}
	case "vectors", "holding", "follow":
		return svcApproach
	case "sfo", "highkey", "lowkey":
		return svcTower
	case "landing":
		if p.Phase == phPattern || p.Phase == phCleared {
			return svcTower
		}
		if far > 20*nm {
			return svcApproach
		}
	case "inbound", "overhead", "crossing", "position":
		if far > 20*nm {
			return svcApproach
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

// wrong renvoie le pilote vers la bonne position. Vrai si c'est le cas.
func (e *Engine) wrong(p *Pilot, svc string) bool {
	if p.Svc == "" || svc == "" || p.Svc == svc || p.Svc == svcApproach && svc == svcTower && p.Phase == phDep {
		return false
	}
	if p.IFR.App == appRadar && svc == svcTower {
		return false // l'approche garde l'avion jusqu'au sol
	}
	if p.Svc == svcTower && p.from == svc {
		return false // on ne renvoie pas un pilote d'où il vient
	}
	e.transfer(p, svc)
	e.say(p, "contact", "", "%s", e.on(p, svc))
	return true
}

// transfer note vers qui part le pilote ; le rappel attend une minute.
func (e *Engine) transfer(p *Pilot, svc string) {
	p.sent, p.told["handoff"] = svc, e.Now()
}

// on dit au pilote de contacter une position.
func (e *Engine) on(p *Pilot, svc string) string {
	if z := zoneOf[e.F]; routeSvc(svc) {
		return e.contact(p, z.station(svc), e.zoneFreqs(z, svc))
	}
	return e.contact(p, e.F.Name+" "+svcNames[svc], e.F.Freqs(svc))
}

// handoff complète un message quand la suite relève d'une autre position.
func (e *Engine) handoff(p *Pilot, svc, same string) string {
	if p.Svc == "" || p.Svc == svc {
		return same
	}
	e.transfer(p, svc)
	return e.on(p, svc)
}

var reTag = regexpMust(`\[[^\]]*\]|\([^)]*\)|\{[^}]*\}|<[^>]*>|=[^=]*=`)

// radioName rend un pseudo prononçable : sans étiquette d'escadron ni symbole.
func radioName(s string) string {
	t := reTag.ReplaceAllString(s, " ")
	if i := strings.LastIndexAny(t, "|/"); i >= 0 && len(strings.TrimSpace(t[i+1:])) > 2 {
		t = t[i+1:]
	}
	t = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' {
			return r
		}
		if x, ok := plain[r]; ok {
			return x
		}
		if r == '\'' {
			return -1
		}
		return ' '
	}, t)
	return strings.Trim(strings.Join(strings.Fields(t), " "), "- ")
}

var plain = map[rune]rune{'é': 'e', 'è': 'e', 'ê': 'e', 'ë': 'e', 'à': 'a', 'â': 'a', 'ä': 'a', 'ç': 'c', 'î': 'i', 'ï': 'i', 'ô': 'o', 'ö': 'o', 'ù': 'u', 'û': 'u', 'ü': 'u', 'É': 'E', 'È': 'E', 'À': 'A', 'Ç': 'C'}

var (
	reAskMil  = regexpMust(`\b(?:military|tactical|oat|cam)\b`)
	reAskCiv  = regexpMust(`\b(?:civil|civilian|control|radar|center|gat|cag)\b`)
	reAskSide = regexpMust(`\b(?:awacs|magic|overlord|darkstar|wizard|focus|picture)\b`)
)

// freqAsk répond à « say Georgia Military frequency ».
func (e *Engine) freqAsk(p *Pilot, q Parsed) {
	n, z := q.Norm, zoneOf[e.F]
	f := e.F
	if d := anyDest(n, e.F); d != nil {
		f = d
	}
	svc := q.Svc
	switch {
	case reAskSide.MatchString(n) && sideFreqs[e.F.Map] != nil && len(sideFreqs[e.F.Map][svcAwacs]) > 0:
		e.say(p, "", "", "%s frequency %s", e.sideName(svcAwacs), freqWords(sideFreqs[e.F.Map][svcAwacs][0]))
		return
	case strings.Contains(n, "tower"):
		svc = svcTower
	case strings.Contains(n, "ground"):
		svc = svcGround
	case strings.Contains(n, "approach") || strings.Contains(n, "departure"):
		svc = svcApproach
	case strings.Contains(n, "atis") || strings.Contains(n, "information"):
		e.say(p, "", "", "%s information frequency %s", f.Name, freqWords(f.AtisFreqs()[0]))
		return
	case z != nil && !z.Old && reAskMil.MatchString(n):
		svc = svcMilitary
	case z != nil && !z.Old && reAskCiv.MatchString(n):
		svc = svcCivil
	case f != e.F:
		svc = svcTower
	default:
		e.say(p, "", "", "say again the station you need, tower, approach, control or military")
		return
	}
	if routeSvc(svc) {
		e.say(p, "", "", "%s frequency %s", z.station(svc), freqWords(e.zoneFreqs(z, svc)[0]))
		return
	}
	e.say(p, "", "", "%s %s frequency %s", f.Name, svcNames[svc], freqWords(f.Freqs(svc)[0]))
}
