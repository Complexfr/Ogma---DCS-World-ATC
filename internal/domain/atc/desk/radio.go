package desk

import (
	"fmt"
	rand "math/rand/v2"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/french"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
)

// Radio speaks to the pilot: names, range, language, mistakes, handoffs.
type Radio struct {
	*State
	Picture *Picture
	Freqs   *Freqs

	Moods  bool // controllers with varied personalities
	Slips  bool // controller mistakes
	slipAt time.Time
	Range  bool // realistic radio range
}

// Say sends a message; kind and rwy describe the expected readback.
func (e *Radio) Say(p *model.Pilot, kind, rwy, f string, a ...any) {
	t := p.Pre + fmt.Sprintf(f, a...)
	p.Pre = ""
	if !station.IsSide(p.Svc) && e.Us() {
		t = phrase.UsStyle(t)
	}
	p.Last, p.LastKind, p.LastRwy, p.LastAt = t, kind, rwy, e.Now()
	head := p.Callsign + ", "
	if !p.Greeted {
		p.Greeted = true
		svc := p.Svc
		if svc == "" {
			if svc = p.Hail; svc == "" {
				svc = station.Tower
			}
		}
		head += e.Station(p, svc) + ", " + e.Persona(p).Hello
	}
	if !e.InReach(p.Svc) {
		if e.Lost != nil {
			e.Lost(p)
		}
		return
	}
	e.Out(p, e.Slip(p, e.InFrench(p.Svc, head+t+".", p.Callsign)))
}

// ReadyCall is the expected report: ready to line up at the holding point, ready
// for departure once on the runway, or from a helicopter pad.
func (e *Radio) ReadyCall(p *model.Pilot) string {
	if o := e.Track(p); o != nil && (o.OnRunway(e.F) || HeloPad(e.F, o)) {
		return "report ready for departure"
	}
	return "report ready for line-up"
}

// AwacsWord keeps a pronounceable name, without a number: "overlord 1-1" becomes "Overlord".
func AwacsWord(s string) string {
	s = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
			return r
		}
		return ' '
	}, phrase.NoAccents(s))
	w := strings.Fields(strings.ToLower(s))
	n := 0
	for i, x := range w {
		if n += len(x) + 1; n > 21 {
			w = w[:i]
			break
		}
		w[i] = strings.ToUpper(x[:1]) + x[1:]
	}
	return strings.Join(w, " ")
}

// SeatVoice gives each controller their own voice, always the same.
func (e *Radio) SeatVoice(p *model.Pilot) int {
	n := len(model.ClearVoices)
	if p == nil {
		return model.ClearVoices[n-1]
	}
	svc := p.Svc
	if svc == "" {
		svc = station.Tower
	}
	seat := e.F.Name
	if station.IsSide(svc) || station.EnRoute(svc) {
		seat = e.F.Map
	}
	return model.ClearVoices[(phrase.Hash(seat)+model.VoiceSlot[svc]*5+e.shiftOf(svc)*7)%n]
}

// SpeaksFrench tells whether a position speaks French.
func (e *Radio) SpeaksFrench(svc string) bool { return e.French }

// InFrench translates a message when the position speaks French.
func (e *Radio) InFrench(svc, text, callsign string) string {
	if !e.SpeaksFrench(svc) {
		return text
	}
	return french.ToFrench(text, callsign, nil)
}

// English turns what the pilot says back into English.
func (e *Radio) English(text string) string {
	e.Said = ""
	if !e.French {
		return text
	}
	e.Said = text
	return french.FromFrench(text)
}

// Shown is the displayed name of a position.
func (e *Radio) Shown(p *model.Pilot, svc string) string {
	if e.SpeaksFrench(svc) {
		return french.FrWordsOf(e.Station(p, svc))
	}
	return e.Station(p, svc)
}

// ---- Controller mistakes -------------------------------------------------------
//
// Rare, never in an emergency, always corrected: the controller either corrects at
// once ("correction"), or fixes a pressure a few seconds later.

const slipEvery = 6 * time.Minute

var (
	reSlip    = regexp.MustCompile(`\b(runway|piste|heading|cap|squawk|transpondez) (\d{4}|\d{3}|\d{2}[LRC]?)\b`)
	rePress   = regexp.MustCompile(`\bQNH (\d{3,4})( hectopascals)?\b`)
	reUrgent  = regexp.MustCompile(`(?i)go around|remettez les gaz|immediately|immédiatement|alert|cancel|annulez|closed|fermée|mayday|traffic|trafic|correction|authenti`)
	reLastNum = regexp.MustCompile(`(\d)-(\d)$`)
)

func swapped(s string) string {
	b := []byte(s)
	for i := len(b) - 1; i > 0; i-- {
		if b[i] != b[i-1] && b[i] <= '9' && b[i-1] <= '9' {
			b[i], b[i-1] = b[i-1], b[i]
			return string(b)
		}
	}
	return ""
}

// Slip sometimes puts a corrected mistake into a message.
func (e *Radio) Slip(p *model.Pilot, text string) string {
	now := e.Now()
	if !e.Slips || p.IFR.Talk || p.Fix != "" || now.Sub(e.slipAt) < slipEvery || reUrgent.MatchString(text) || rand.IntN(12) > 0 {
		return text
	}
	t := e.SlipAs(p, text, rand.IntN(3))
	if t != text {
		e.slipAt = now
	}
	return t
}

func (e *Radio) SlipAs(p *model.Pilot, text string, kind int) string {
	if kind == 2 { // wrong pressure, corrected later
		if m := rePress.FindStringSubmatchIndex(text); m != nil {
			v, _ := strconv.Atoi(text[m[2]:m[3]])
			bad := fmt.Sprint(v + 10)
			p.Fix, p.FixBad, p.FixAt = "correction, "+text[m[0]:m[1]], bad, e.Now().Add(9*time.Second)
			return text[:m[2]] + bad + strings.TrimSuffix(text[m[3]:m[1]], " hectopascals") + text[m[1]:]
		}
		kind = 0
	}
	if kind == 1 { // wrong callsign
		if m := reLastNum.FindStringSubmatch(p.Callsign); m != nil && strings.HasPrefix(text, p.Callsign+", ") {
			n := int(m[2][0]-'0')%4 + 1
			return strings.TrimSuffix(p.Callsign, m[2]) + fmt.Sprint(n) + ", correction, " + text
		}
	}
	m := reSlip.FindStringSubmatchIndex(text)
	if m == nil {
		return text
	}
	word, num := text[m[2]:m[3]], text[m[4]:m[5]]
	bad := swapped(num)
	if word == "runway" || word == "piste" {
		bad = e.F.Other(num)
	}
	if v, err := strconv.Atoi(bad); err != nil && word != "runway" && word != "piste" || (word == "heading" || word == "cap") && v > 360 || bad == num || bad == "" {
		return text
	}
	return text[:m[0]] + word + " " + bad + ", correction, " + text[m[0]:]
}

// FixTick corrects the wrong pressure given.
func (e *Radio) FixTick(p *model.Pilot, quiet bool) {
	if p.Fix != "" && quiet && e.Now().After(p.FixAt) {
		s := p.Fix
		p.Fix = ""
		e.Say(p, "", "", "%s", s)
	}
}

// Caught: the pilot points out or repeats the wrong pressure.
func (e *Radio) Caught(p *model.Pilot, norm string) bool {
	if p.Fix == "" || !strings.Contains(norm, p.FixBad) {
		return false
	}
	s := p.Fix
	p.Fix = ""
	e.Say(p, "", "", "my mistake, %s", s)
	return true
}

func (e *Radio) shiftOf(svc string) int {
	if e.Air == nil || e.Air.Shifts[SeatKey(e.State, svc)] == nil {
		return 0
	}
	return e.Air.Shifts[SeatKey(e.State, svc)].N
}

func (e *Radio) Learn(p *model.Pilot, norm, in string, w int) {
	if e.Teach != nil && in != "" {
		svc := ""
		if station.IsSide(p.Svc) {
			svc = p.Svc
		}
		e.Teach(p, svc, norm, in, w)
	}
}

// NotGot keeps a phrase to link to the next one.
func (e *Radio) NotGot(p *model.Pilot, norm string) {
	if p.Unclear = append(p.Unclear, nlu.Unclear{Norm: norm, At: e.Now()}); len(p.Unclear) > 2 {
		p.Unclear = p.Unclear[1:]
	}
}

// Understood links the missed phrases to the one just understood.
func (e *Radio) Understood(p *model.Pilot, in string) {
	for _, u := range p.Unclear {
		if e.Now().Sub(u.At) < nlu.LessonDelay {
			e.Learn(p, u.Norm, in, 1)
		}
	}
	p.Unclear = nil
}

// Objected removes what a learned phrase has just wrongly triggered.
func (e *Radio) Objected(p *model.Pilot, in string) {
	if u := p.Taught; u.In != "" && e.Now().Sub(u.At) < 25*time.Second && (in == "negative" || in == "disregard") {
		e.Learn(p, u.Norm, u.In, -nlu.LessonSure)
	}
	p.Taught = nlu.Taught{}
}

func (e *Radio) Persona(p *model.Pilot) phrase.Persona {
	if !e.Moods || p == nil {
		return phrase.Personas[0]
	}
	return phrase.Personas[(e.SeatVoice(p)/5)%len(phrase.Personas)]
}

// PresetTalk handles replies to a channel change: readback, wrong channel, request
// for the frequency. True if the message ends there.
func (e *Radio) PresetTalk(p *model.Pilot, norm, text, raw string) bool {
	c := &e.Freqs.Push
	if c.Name == "" || e.Now().Sub(c.At) > 3*time.Minute {
		return false
	}
	t := norm + " . " + strings.Join(strings.Fields(strings.NewReplacer("'", " ", "’", " ", "-", " ", ",", " ", ".", " ").Replace(strings.ToLower(phrase.NoAccents(raw)))), " ")
	if strings.Contains(t, "tacan") {
		return false
	}
	bad := c.Ch > 0 && (reBadPreset.MatchString(t) || norm == "negative")
	if bad || reSayFreq.MatchString(t) {
		f := c.freq
		if c.Ch > 0 {
			f = model.FreqWords(c.Mhz)
		}
		if bad {
			if e.Freqs.BadCh == nil {
				e.Freqs.BadCh = map[float64]bool{}
			}
			e.Freqs.BadCh[c.Mhz] = true
			c.Ch, c.freq = 0, f
		}
		c.At = e.Now()
		e.Say(p, "contact", "", "roger, contact %s on %s", c.Name, f)
		return true
	}
	if n := SaidChannel(text); n > 0 && c.Ch > 0 && e.Now().Sub(c.At) < time.Minute {
		if n != c.Ch {
			e.Say(p, "contact", "", "negative, contact %s, push %s", c.Name, c.Channel())
		}
		return true
	}
	return false
}

// Altimeter unit by aircraft. A type not listed is in hectopascals, except in
// Nevada.
var (
	inHgPlanes = strings.Fields("FA-18 EA-18 F-4 F-5 F-14 F-15 F-16 F-86 F-100 F-104 VSN_F A-4 A-10 AV8B AH-6 AH-64 OH-6 OH58 CH-47 UH- MH- SH- C-130 HERCULES P-47 P-51 TF-51 F4U T-45")
	mmHgPlanes = strings.Fields("MIG- SU- J-11 KA-50 MI-8 MI-24 YAK-52 LA-7 I-16")
)

func pressUnit(typ string) string {
	u := strings.ToUpper(typ)
	if strings.HasPrefix(u, "MIG-29G") { // German version
		return "hpa"
	}
	for _, x := range inHgPlanes {
		if strings.HasPrefix(u, x) {
			return "inhg"
		}
	}
	for _, x := range mmHgPlanes {
		if strings.HasPrefix(u, x) {
			return "mmhg"
		}
	}
	return ""
}

// Press says a pressure in hectopascals in the aircraft's unit, then in the other.
// name and us name it in each unit.
func (e *Radio) Press(name, us string, v float64) string {
	h, i := name+" "+model.Hpa(v), fmt.Sprintf("%s %.2f", us, v/33.8639)
	switch {
	case e.InHg:
		return i
	case e.HPa:
		return h
	}
	unit := ""
	if e.Tr.Own != nil {
		unit = pressUnit(e.Tr.Own.Type)
	}
	if unit == "" && e.Us() {
		unit = "inhg"
	}
	switch unit {
	case "inhg":
		return i + ", " + h
	case "mmhg":
		return h + fmt.Sprintf(", %.0f millimeters", v/1.33322)
	}
	return h + ", " + i
}

// Us is true where people talk as in the United States.
func (e *Radio) Us() bool {
	z := geo.ZoneOf[e.F]
	return z != nil && z.Codes == "us" && !e.French
}

// Need tells which position handles a request, or "" if all of them can.
func (e *Radio) Need(p *model.Pilot, q nlu.Parsed) string {
	o := e.Track(p)
	ground := o != nil && o.Ground || o == nil && (p.Phase == model.PhNew || p.Phase == model.PhStart || p.Phase == model.PhTaxi || p.Phase == model.PhHold || p.Phase == model.PhRollout)
	parked := ground && (p.Phase == model.PhNew || p.Phase == model.PhStart) && (o == nil || !o.OnRunway(e.F) && o.Pos.Sub(e.HoldPos(p, e.Dep(p))).Len() > 150)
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
		if parked || p.Phase == model.PhTaxi {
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
		if p.Phase == model.PhPattern || p.Phase == model.PhCleared {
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

// Wrong sends the pilot to the right position. True if it did.
func (e *Radio) Wrong(p *model.Pilot, svc string) bool {
	if p.Svc == "" || svc == "" || p.Svc == svc || p.Svc == station.Approach && svc == station.Tower && p.Phase == model.PhDep {
		return false
	}
	if p.IFR.App == model.AppRadar && svc == station.Tower {
		return false // approach keeps the aircraft down to the ground
	}
	if p.Svc == station.Tower && p.From == svc {
		return false // do not send a pilot back where they came from
	}
	e.Transfer(p, svc)
	e.Say(p, "contact", "", "%s", e.On(p, svc))
	return true
}

// Transfer notes who the pilot is leaving for; the reminder waits one minute.
func (e *Radio) Transfer(p *model.Pilot, svc string) {
	p.Sent, p.Told["handoff"] = svc, e.Now()
}

// On tells the pilot to contact a position.
func (e *Radio) On(p *model.Pilot, svc string) string {
	if z := geo.ZoneOf[e.F]; station.EnRoute(svc) {
		return e.Freqs.Contact(p, z.Station(svc), e.Freqs.ZoneFreqs(z, svc))
	}
	return e.Freqs.Contact(p, e.F.Name+" "+station.Names[svc], e.F.Freqs(svc))
}

// Handoff completes a message when what follows belongs to another position.
func (e *Radio) Handoff(p *model.Pilot, svc, same string) string {
	if p.Svc == "" || p.Svc == svc {
		return same
	}
	e.Transfer(p, svc)
	return e.On(p, svc)
}

// FreqAsk answers "say Georgia Military frequency".
func (e *Radio) FreqAsk(p *model.Pilot, q nlu.Parsed) {
	n, z := q.Norm, geo.ZoneOf[e.F]
	f := e.F
	if d := model.AnyDest(n, e.F); d != nil {
		f = d
	}
	svc := q.Svc
	switch {
	case phrase.ReAskSide.MatchString(n) && geo.SideFreqs[e.F.Map] != nil && len(geo.SideFreqs[e.F.Map][station.Awacs]) > 0:
		e.Say(p, "", "", "%s frequency %s", e.SideName(station.Awacs), model.FreqWords(geo.SideFreqs[e.F.Map][station.Awacs][0]))
		return
	case strings.Contains(n, "tower"):
		svc = station.Tower
	case strings.Contains(n, "ground"):
		svc = station.Ground
	case strings.Contains(n, "approach") || strings.Contains(n, "departure"):
		svc = station.Approach
	case strings.Contains(n, "atis") || strings.Contains(n, "information"):
		e.Say(p, "", "", "%s information frequency %s", f.Name, model.FreqWords(f.AtisFreqs()[0]))
		return
	case z != nil && !z.Old && phrase.ReAskMil.MatchString(n):
		svc = station.Military
	case z != nil && !z.Old && phrase.ReAskCiv.MatchString(n):
		svc = station.Civil
	case f != e.F:
		svc = station.Tower
	default:
		e.Say(p, "", "", "say again the station you need, tower, approach, control or military")
		return
	}
	if station.EnRoute(svc) {
		e.Say(p, "", "", "%s frequency %s", z.Station(svc), model.FreqWords(e.Freqs.ZoneFreqs(z, svc)[0]))
		return
	}
	e.Say(p, "", "", "%s %s frequency %s", f.Name, station.Names[svc], model.FreqWords(f.Freqs(svc)[0]))
}

var dcsCallsigns = strings.Fields("enfield springfield uzi colt dodge ford chevy pontiac hawg boar pig tusk viper venom lobo cowboy python rattler panther wolf weasel wild ninja jedi hornet squid ragin roman sting jury joker ram hawk devil check snake dude thud gunny trek sniper sled best jazz rage tahoe bone dark vader buff dump kenworth heavy trash cargo ascot texaco arco shell overlord magic wizard focus darkstar axeman darknight warrior pointer eyeball moonbeam whiplash finger pinpoint ferret shaba playboy hammer jaguar deathstar anvil firefly mantis badger apache crow sioux gatling gunslinger hammerhead bootleg palehorse carnivor saber mirage rafale cobra ghost raven falcon eagle bandit maverick iceman")

var reSpokenCall = regexp.MustCompile(`\b([a-z]{3,12}) (\d)[ .]?(\d)?\b`)

// LearnCall remembers a DCS callsign said on the radio by another player.
func LearnCall(text string) string {
	var q nlu.Parsed
	t := nlu.Normalize(text, "", nil, &q)
	for _, m := range reSpokenCall.FindAllStringSubmatch(t, -1) {
		if slices.Contains(dcsCallsigns, m[1]) {
			c := strings.ToUpper(m[1][:1]) + m[1][1:] + " " + m[2]
			if m[3] != "" {
				c += "-" + m[3]
			}
			return c
		}
	}
	return ""
}

// SvcFreqs returns all the frequencies of the station in contact.
func (e *Radio) SvcFreqs(p *model.Pilot) []float64 {
	switch {
	case station.IsSide(p.Svc):
		return e.Freqs.StationFreqs(p.Svc)
	case station.EnRoute(p.Svc):
		return e.Freqs.ZoneFreqs(e.Zone(p), p.Svc)
	case p.Svc == "":
		return e.F.Freqs(station.Tower)
	}
	return e.F.Freqs(p.Svc)
}

func SvcFreq(e *State, p *model.Pilot) string {
	if station.IsSide(p.Svc) {
		return station.Mhz(geo.SideFreqs[e.F.Map][p.Svc][:1])
	}
	if station.EnRoute(p.Svc) {
		return station.Mhz(e.Zone(p).Freqs(p.Svc)[:1])
	}
	return e.F.FreqText(p.Svc)
}
