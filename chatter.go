package main

import (
	"hash/fnv"
	"math"
	"slices"
	"strings"
	"time"
)

// Voices best understood by a recogniser, in a test of 181 voices.
var clearVoices = []int{75, 90, 140, 175, 205, 270, 285, 300, 305, 335, 390, 395, 435, 450, 455, 475, 490, 495, 505, 550, 565, 570, 580, 585, 595, 625, 635, 680, 685, 690, 695, 700, 725, 745, 750, 775, 790, 900}

func hash(s string) int {
	h := fnv.New32a()
	h.Write([]byte(s))
	return int(h.Sum32() >> 1)
}

var voiceSlot = map[string]int{svcTower: 0, svcGround: 1, svcApproach: 2, svcCivil: 3, svcMilitary: 4, svcAwacs: 5, svcMarshal: 6, svcBoat: 7, svcBoatApp: 3, svcJtac: 9, svcRange: 10, "atis": 8}

// voiceOf returns the voice of a position; negative, it is French.
func (e *Engine) voiceOf(p *Pilot) int {
	if p != nil && e.speaksFrench(p.Svc) {
		return -1 - e.seatVoice(p)%6
	}
	return e.seatVoice(p)
}

// seatVoice gives each controller their own voice, always the same.
func (e *Engine) seatVoice(p *Pilot) int {
	n := len(clearVoices)
	if p == nil {
		return clearVoices[n-1]
	}
	svc := p.Svc
	if svc == "" {
		svc = svcTower
	}
	seat := e.F.Name
	if sideSvc(svc) || routeSvc(svc) {
		seat = e.F.Map
	}
	return clearVoices[(hash(seat)+voiceSlot[svc]*5+e.shiftOf(svc)*7)%n]
}

// Line is one phrase of the radio chatter.
type Line struct {
	Who   string // station or callsign
	Text  string
	Pilot bool
	Voice int
}

// Talk is an exchange between ATC and another aircraft, on one frequency.
type Talk struct {
	F     *Airfield
	Svc   string
	Lines []Line
	At    time.Time // not before
	busy  bool      // a phrase is being transmitted
	next  time.Time // next phrase, not before
}

// chatState tracks what has already been said about another aircraft.
type chatState struct {
	stage  string
	at     time.Time
	call   string
	parked Vec
	still  time.Time // stationary since
	rwy    string    // runway cleared for takeoff
	seen   bool
}

var chatCalls = []string{"Enfield", "Springfield", "Uzi", "Dodge", "Ford", "Chevy", "Pontiac", "Hawk", "Viper", "Jedi"}

// chatCall returns an aircraft's callsign: the DCS one if it can be pronounced,
// otherwise a stable callsign derived from its identifier.
func (e *Engine) chatCall(t *Track) string {
	if c := learnCall(t.Pilot); c != "" {
		return c
	}
	h := hash(t.ID)
	own := ""
	if p := e.Pilots["own"]; p != nil {
		own = strings.ToLower(p.Callsign)
	}
	for i := range chatCalls {
		n := chatCalls[(h+i)%len(chatCalls)]
		if own == "" || !strings.HasPrefix(own, strings.ToLower(n)) {
			return n + " " + string(rune('1'+h/16%8)) + "-" + string(rune('1'+h/256%4))
		}
	}
	return "Enfield 1-1"
}

// chatter composes ATC's exchanges with the airfield's other aircraft, from what
// they are really doing. skip leaves out the players' aircraft, who speak for
// themselves; idle keeps only the orders given to AI aircraft.
func (e *Engine) chatter(idle bool, skip func(*Track) bool) (out []*Talk) {
	now := e.Now()
	if e.chat == nil {
		e.chat = map[string]*chatState{}
	}
	for id, c := range e.chat {
		if now.Sub(c.at) > 5*time.Minute && e.Tr.Others[id] == nil {
			delete(e.chat, id)
		}
	}
	p := e.Pilots["own"]
	if p == nil {
		return
	}
	if len(e.iaLines) > 0 {
		out = append(out, &Talk{F: e.F, Svc: svcTower, Lines: e.iaLines, At: now})
		e.iaLines = nil
	}
	out, e.talks = append(out, e.talks...), nil
	if idle {
		return
	}
	for _, t := range e.others(p) {
		if helo(t.Type) || e.sideOf(t) == "hostile" || skip != nil && skip(t) || t.Pos.Sub(e.F.Center()).Len() > 30*nm {
			continue
		}
		c := e.chat[t.ID]
		if c == nil {
			c = &chatState{call: e.chatCall(t), parked: t.Pos}
			e.chat[t.ID] = c
		}
		out = append(out, e.chatOf(p, t, c)...)
	}
	return
}

// chatOf returns the exchanges called for by what an aircraft has just done.
func (e *Engine) chatOf(p *Pilot, t *Track, c *chatState) (out []*Talk) {
	now := e.Now()
	first := !c.seen
	c.seen = true
	stage := e.chatStage(t, c)
	if stage == "" || stage == c.stage && stage != "wait" && stage != "hold" {
		return
	}
	was := c.stage
	c.stage, c.at = stage, now
	if first && stage != "final" && stage != "inbound" {
		return // already in this state when we arrived
	}
	arr, dep := e.Runways()
	var k *Talk
	on := func(svc string, after time.Duration) {
		k = &Talk{F: e.F, Svc: svc, At: now.Add(after)}
		out = append(out, k)
	}
	add := func(who, text string, pilot bool, voice int) {
		k.Lines = append(k.Lines, e.lineOf(k.Svc, who, c.call, text, pilot, voice))
	}
	name := func() string { return e.F.Name + " " + svcNames[k.Svc] }
	say := func(text string) {
		q := *p
		q.Svc = k.Svc
		add(name(), c.call+", "+text, false, e.seatVoice(&q))
	}
	pilot := func(text string) { add(c.call, text, true, clearVoices[hash(c.call)%len(clearVoices)]) }
	hello := func(text string) { pilot(name() + ", " + c.call + ", " + text) }
	freq := func(svc string) string { return mhz(e.F.Freqs(svc)[:1]) }

	switch stage {
	case "taxi":
		on(svcGround, 0)
		hold := e.F.HoldText(dep)
		if r := e.F.Route(t.Pos, dep); r != nil {
			if hold = r.holdText(dep); len(r.Via) > 0 {
				hold += ", via " + list(r.Via)
			}
		}
		hello("request taxi")
		say("taxi to " + hold + ", " + trim(e.qnhText()))
		pilot(hold + ", " + c.call)
	case "ready", "hold":
		on(svcTower, 0)
		why := e.runwayBlocked(p, t, dep)
		if stage == "ready" {
			hello("holding point runway " + dep + ", ready for departure")
			if why != "" {
				say("hold short runway " + dep + ", " + why)
				pilot("holding short runway " + dep + ", " + c.call)
				c.stage = "hold"
				return
			}
		} else if why != "" {
			return nil
		}
		say("runway " + dep + ", " + e.windText() + "cleared for takeoff")
		pilot("cleared for takeoff runway " + dep + ", " + c.call)
		c.stage, c.rwy = "go", dep
	case "roll":
		rwy := dep
		if math.Abs(angDiff(t.Trk, e.F.RwyHdg(rwy))) > 90 {
			rwy = e.F.Other(rwy)
		}
		if c.rwy == rwy {
			return
		}
		on(svcTower, 0)
		say("runway " + rwy + ", " + e.windText() + "cleared for takeoff")
		pilot("cleared for takeoff runway " + rwy + ", " + c.call)
	case "away":
		c.rwy = ""
		if was != "roll" && was != "go" {
			return
		}
		on(svcTower, 0)
		say("contact " + e.F.Name + " Approach, " + freq(svcApproach) + ", good day")
		pilot(freq(svcApproach) + ", " + c.call)
		on(svcApproach, 12*time.Second)
		hello("airborne")
		say("identified, report leaving the zone")
		pilot("wilco, " + c.call)
	case "out":
		on(svcApproach, 0)
		hello("leaving the zone")
		say("frequency change approved, good day")
		pilot("good day, " + c.call)
	case "inbound":
		on(svcApproach, 0)
		at := t.Pos.Sub(e.F.Center())
		hello(miles(at.Len()) + " " + cardinal(at.Hdg()) + ", inbound for landing")
		say("identified, runway " + arr + " in use, " + trim(e.qnhText()))
		pilot("runway " + arr + ", " + c.call)
	case "tower":
		on(svcApproach, 0)
		say("contact " + e.F.Name + " Tower, " + freq(svcTower) + ", good day")
		pilot(freq(svcTower) + ", " + c.call)
	case "pattern":
		on(svcTower, 0)
		rwy := e.legRwy(t, "downwind")
		hello("downwind runway " + rwy)
		say("report final runway " + rwy)
		pilot("wilco, " + c.call)
	case "final", "wait":
		on(svcTower, 0)
		rwy := e.legRwy(t, "final")
		why := e.runwayBlocked(p, t, "")
		if stage == "wait" && (why != "" || rwy == "") {
			return nil
		}
		if stage == "final" {
			_, d := t.Leg(e.F, rwy)
			hello(strings.Replace(miles(d), "miles", "mile", 1) + " final runway " + rwy)
			if why != "" {
				say("continue approach runway " + rwy + ", " + why)
				pilot("continue approach, " + c.call)
				c.stage = "wait"
				return
			}
		}
		say("runway " + rwy + ", " + e.windText() + "cleared to land")
		pilot("cleared to land runway " + rwy + ", " + c.call)
		c.stage = "final"
	case "around":
		on(svcTower, 0)
		pilot(c.call + ", going around")
		say("report downwind")
		pilot("wilco, " + c.call)
	case "clear":
		on(svcGround, 0)
		via := ""
		if r := e.F.RouteTo(t.Pos, e.F.Parking); r != nil && len(r.Via) > 0 {
			via = " via " + list(r.Via)
		}
		hello("runway vacated")
		say("taxi to parking" + via)
		pilot("taxi to parking" + via + ", " + c.call)
		c.still = time.Time{}
	}
	return
}

// lineOf puts a phrase in the position's language.
func (e *Engine) lineOf(svc, who, call, text string, pilot bool, voice int) Line {
	if e.speaksFrench(svc) {
		if voice = -1 - voice%6; pilot {
			text = frSay(text, call) + "."
		} else {
			who, text = frWordsOf(who), e.french(svc, text, call)
		}
	}
	return Line{Who: who, Text: text, Pilot: pilot, Voice: voice}
}

// legRwy returns the runway whose leg the aircraft is flying.
func (e *Engine) legRwy(t *Track, leg string) string {
	arr, _ := e.Runways()
	for _, r := range []string{arr, e.F.Other(arr)} {
		if l, _ := t.Leg(e.F, r); l == leg {
			return r
		}
	}
	return ""
}

// runwayBlocked says why an aircraft must wait. dep: takeoff runway, empty for a
// landing aircraft.
func (e *Engine) runwayBlocked(p *Pilot, t *Track, dep string) string {
	if e.runwayTaken(p, t) {
		return "traffic on the runway"
	}
	if dep == "" {
		return ""
	}
	l := e.others(p)
	if o := e.track(p); o != nil {
		l = append(l, o)
	}
	for _, x := range l {
		if leg, d := x.Leg(e.F, dep); x.ID != t.ID && leg == "final" && d < 3*nm {
			return "traffic on final"
		}
	}
	return ""
}

func helo(typ string) bool { return spokenType(typ) == "helicopter" }

// runwayTaken says whether the runway is promised to another aircraft, the player included.
func (e *Engine) runwayTaken(p *Pilot, t *Track) bool {
	o := e.track(p)
	if o != nil && (o.onRunway(e.F) || p.Phase == phTakeoff && o.Ground || p.Phase == phLineup) {
		return true
	}
	for _, x := range e.others(p) {
		if x.ID != t.ID && x.onRunway(e.F) {
			return true
		}
	}
	return false
}

// chatStage sums up what an aircraft is doing; "": nothing to say.
func (e *Engine) chatStage(t *Track, c *chatState) string {
	onRwy, center := t.onRunway(e.F), e.F.Center()
	dist := t.Pos.Sub(center).Len()
	in := func(l ...string) bool { return slices.Contains(l, c.stage) }
	if t.Ground {
		if t.GS > 1 {
			c.still = time.Time{}
		} else if c.still.IsZero() {
			c.still = e.Now()
		}
		if in("clear", "out") && !c.still.IsZero() && e.Now().Sub(c.still) > 3*time.Minute {
			c.stage, c.parked, c.rwy = "", t.Pos, "" // parked: another flight can follow
		}
		off := math.Abs(angDiff(t.Trk, e.F.Course))
		_, dep := e.Runways()
		d, a := e.F.Rel(dep, t.Pos)
		moved := t.Pos.Sub(c.parked).Len()
		switch {
		case onRwy && in("final", "wait", "landed", "around", "tower", "inbound", "pattern"):
			return "landed"
		case onRwy && t.GS > 15 && min(off, 180-off) < 30 && !in("clear"):
			return "roll"
		case onRwy:
			return ""
		case in("landed"):
			return "clear"
		case in("hold"):
			return "hold"
		case in("taxi") && math.Abs(a) < 260 && math.Abs(d) < 300 && moved > 60:
			return "ready"
		case in("") && t.GS > 6 && moved > 30 && math.Abs(a) >= 150:
			return "taxi"
		}
		return ""
	}
	agl, land := t.agl(e.F), t.VS < 300 && t.GS < 260
	switch {
	case in("roll", "go", "landed") && agl > 500:
		return "away"
	case in("final", "wait") && t.VS > 700 && agl > 150 && t.GS > 90:
		return "around"
	case in("wait"):
		return "wait"
	case in("roll", "go", "landed", "final"):
		return ""
	}
	if r := e.legRwy(t, "final"); r != "" && land {
		if _, d := t.Leg(e.F, r); d < 5*nm && d > 0.7*nm {
			return "final"
		}
	}
	home := math.Abs(angDiff(t.Trk, center.Sub(t.Pos).Hdg()))
	switch {
	case in("inbound") && dist < 10*nm && home < 60:
		return "tower"
	case in("away", "around") && agl < 3000 && t.GS < 300 && dist < 7*nm && math.Abs(t.VS) < 500 && e.legRwy(t, "downwind") != "":
		return "pattern"
	case in("away") && dist > 18*nm && home > 90:
		return "out"
	case (in("", "out") || in("away") && t.VS < -300) && dist > 10*nm && dist < 28*nm && home < 30 && t.GS < 420 && (t.VS < -300 || agl < 6000) && t.VS < 300:
		return "inbound"
	}
	return ""
}

// ---- Application side ----------------------------------------------------

const talkLife = 40 * time.Second // beyond this, the exchange no longer makes sense

// talks queues the new exchanges and removes the old ones.
func talks(l, more []*Talk, now time.Time) []*Talk {
	return slices.DeleteFunc(append(l, more...), func(k *Talk) bool {
		return !k.busy && (len(k.Lines) == 0 || now.Sub(k.At) > talkLife)
	})
}

// ambiance plays these exchanges when the frequency is free. A message for the
// player, or their own transmission, cuts them off. In Shared mode, see airTalk.
func (a *App) ambiance() {
	var wait []*Talk
	for range time.Tick(time.Second) {
		a.mu.Lock()
		if a.sh != nil || a.paused || a.e.Tr.Own == nil {
			wait = nil
			a.mu.Unlock()
			continue
		}
		epoch, e, now := a.epoch, a.e, a.e.Now()
		wait = talks(wait, e.chatter(!a.cfg.Chatter, nil), now)
		busy := func() bool {
			return a.rxSvc != "" || len(a.speech) > 0 || a.talking || a.calibRec > 0 || a.epoch != epoch || a.e != e
		}
		quiet := time.Since(a.own().lastAt) > 6*time.Second && time.Since(a.own().talkAt) > 6*time.Second
		if a.syn == nil || busy() || !quiet {
			a.mu.Unlock()
			continue
		}
		i := slices.IndexFunc(wait, func(k *Talk) bool {
			p := *a.own()
			p.Svc = k.Svc
			return k.F == e.F && !now.Before(k.At) && a.reaches(&p)
		})
		if i < 0 {
			a.mu.Unlock()
			continue
		}
		l := wait[i].Lines
		wait = slices.Delete(wait, i, i+1)
		syn, c := a.syn, a.cfg
		a.mu.Unlock()
		for _, x := range l {
			pcm, rate := syn.Speak(x.Text, x.Voice, float32(c.Speed)*1.05)
			a.mu.Lock()
			stop := busy()
			if !stop {
				a.logLine("autre", x.Text, x.Who)
			}
			a.mu.Unlock()
			if stop {
				break
			}
			cut := false
			playPCM(c.Out, radio(pcm, max(rate, 1), c.Volume*0.75, c.Radio), rate, func() bool {
				a.mu.Lock()
				defer a.mu.Unlock()
				cut = busy()
				return cut
			})
			if cut {
				break
			}
			time.Sleep(500 * time.Millisecond)
		}
	}
}

// airTalk lets every player hear the other aircraft's exchanges, phrase by phrase,
// to leave room for whoever is calling (lock held).
func (s *Shared) airTalk(now time.Time) {
	a := s.a
	if !s.active() {
		s.talks = nil
		return
	}
	peers := s.net.Peers()
	flesh := func(t *Track) bool {
		return t.ID == a.ownID || slices.ContainsFunc(peers, func(p srsPeer) bool { return (&seat{peer: p}).is(Obs{ID: t.ID, Pilot: t.Pilot}) })
	}
	engines := []*Engine{}
	if a.e.Tr.Own != nil {
		engines = append(engines, a.e)
	}
	for _, x := range s.seats {
		if e := s.engine(x); !slices.Contains(engines, e) {
			engines = append(engines, e)
		}
	}
	done := map[*Airfield]bool{}
	for _, e := range engines {
		s.talks = talks(s.talks, e.chatter(!a.cfg.Chatter || done[e.F], flesh), now)
		done[e.F] = true
	}
	taken := map[string]bool{} // only one exchange at a time per position
	for _, k := range s.talks {
		seat := k.F.Name + k.Svc
		if now.Before(k.At) || taken[seat] || len(k.Lines) == 0 {
			continue
		}
		taken[seat] = true
		if k.busy || now.Before(k.next) || slices.ContainsFunc(engines, func(e *Engine) bool { return e.F == k.F && e.inTalk(k.Svc, now) }) {
			continue
		}
		s.airLine(k, peers, now)
	}
}

// inTalk says whether the player has just been talking with this position.
func (e *Engine) inTalk(svc string, now time.Time) bool {
	p := e.Pilots["own"]
	return p != nil && (p.Svc == svc || p.Svc == "" && svc == svcTower) && (now.Sub(p.lastAt) < 6*time.Second || now.Sub(p.talkAt) < 6*time.Second)
}

// airLine transmits the next phrase on the monitored frequencies (lock held).
func (s *Shared) airLine(k *Talk, peers []srsPeer, now time.Time) {
	x, fs := k.Lines[0], k.F.Freqs(k.Svc)
	if s.grp != nil {
		k.Lines = k.Lines[1:]
		k.next = now.Add(time.Duration(len(x.Text))*70*time.Millisecond + time.Second)
		m := groupMsg{T: saidATC, F: fs, Text: x.Text, Who: x.Who, Svc: k.Svc, Voice: x.Voice, Mood: 1}
		s.cast(m)
		s.groupPlay(m, false)
		return
	}
	type call struct {
		side int
		on   tuning
	}
	var to []call
	for _, p := range peers {
		for _, t := range s.tuned(p) {
			c := call{p.Coalition, t}
			if slices.ContainsFunc(fs, func(v float64) bool { return math.Abs(v-t.MHz()) < 0.012 }) && !slices.Contains(to, c) {
				to = append(to, c)
			}
		}
	}
	if slices.ContainsFunc(to, func(c call) bool { return s.net.busy(c.on.Hz) || s.net.Queued(c.on) > 0 }) {
		return // someone is talking
	}
	k.Lines = k.Lines[1:]
	if len(to) == 0 {
		k.next = now.Add(4 * time.Second) // said to nobody, without a voice
		return
	}
	s.a.logLine("autre", x.Text, x.Who)
	k.busy = true
	left := len(to)
	for _, c := range to {
		s.speak(c.side, c.on, x.Text, x.Voice, func() {
			if left--; left == 0 {
				k.busy, k.next = false, time.Now().Add(300*time.Millisecond)
			}
		})
	}
}
