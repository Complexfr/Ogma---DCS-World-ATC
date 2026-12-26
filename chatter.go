package main

import (
	"hash/fnv"
	"math"
	"strings"
	"time"
)

// Voix les mieux comprises par un reconnaisseur, sur un essai de 181 voix.
var clearVoices = []int{75, 90, 140, 175, 205, 270, 285, 300, 305, 335, 390, 395, 435, 450, 455, 475, 490, 495, 505, 550, 565, 570, 580, 585, 595, 625, 635, 680, 685, 690, 695, 700, 725, 745, 750, 775, 790, 900}

func hash(s string) int {
	h := fnv.New32a()
	h.Write([]byte(s))
	return int(h.Sum32() >> 1)
}

var voiceSlot = map[string]int{svcTower: 0, svcGround: 1, svcApproach: 2, svcCivil: 3, svcMilitary: 4, svcAwacs: 5, svcMarshal: 6, svcBoat: 7, svcBoatApp: 3, svcJtac: 9, svcRange: 10, "atis": 8}

// voiceOf donne la voix d'une position ; négative, elle est française.
func (e *Engine) voiceOf(p *Pilot) int {
	if p != nil && e.speaksFrench(p.Svc) {
		return -1 - e.seatVoice(p)%6
	}
	return e.seatVoice(p)
}

// seatVoice donne à chaque contrôleur sa propre voix, toujours la même.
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

// Line est une phrase de l'ambiance radio.
type Line struct {
	Who   string // station ou indicatif
	Text  string
	Pilot bool
	Voice int
}

// chatState suit ce qui a déjà été dit d'un autre avion.
type chatState struct {
	stage  string
	at     time.Time
	call   string
	parked Vec
	seen   bool
}

var chatCalls = []string{"Enfield", "Springfield", "Uzi", "Dodge", "Ford", "Chevy", "Pontiac", "Hawk", "Viper", "Jedi"}

// chatCall donne l'indicatif d'un avion : celui de DCS s'il se prononce, sinon
// un indicatif stable tiré de son identifiant.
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

// chatter compose les échanges de l'ATC avec les autres avions du terrain,
// d'après ce qu'ils font vraiment. Une seule situation par appel.
func (e *Engine) chatter() (svc string, l []Line) {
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
		l, e.iaLines = e.iaLines, nil
		return svcTower, l
	}
	arr, dep := e.Runways()
	for _, t := range e.others(p) {
		if t.Pos.Sub(e.F.Center()).Len() > 15*nm || helo(t.Type) {
			continue
		}
		c := e.chat[t.ID]
		if c == nil {
			c = &chatState{call: e.chatCall(t), parked: t.Pos}
			e.chat[t.ID] = c
		}
		first := !c.seen
		c.seen = true
		stage := e.chatStage(t, c)
		if stage == "" || stage == c.stage {
			continue
		}
		was := c.stage
		c.stage, c.at = stage, now
		if first && stage != "final" || len(l) > 0 {
			continue // déjà dans cet état à notre arrivée
		}
		tower, ground := e.F.Name+" Tower", e.F.Name+" Ground"
		say := func(s, text string) {
			q := *p
			q.Svc = s
			l = append(l, Line{Who: map[string]string{svcTower: tower, svcGround: ground}[s], Text: c.call + ", " + text, Voice: e.seatVoice(&q)})
		}
		pilot := func(text string) {
			l = append(l, Line{Who: c.call, Text: text, Pilot: true, Voice: clearVoices[hash(c.call)%len(clearVoices)]})
		}
		switch stage {
		case "taxi":
			svc = svcGround
			hold := e.F.HoldText(dep)
			if r := e.F.Route(t.Pos, dep); r != nil {
				if hold = "holding point " + r.Hold + ", runway " + dep; len(r.Via) > 0 {
					hold += ", via " + list(r.Via)
				}
			}
			pilot(ground + ", " + c.call + ", request taxi")
			say(svcGround, "taxi to "+hold+", "+trim(e.qnhText()))
			pilot(hold + ", " + c.call)
		case "roll":
			svc = svcTower
			rwy := dep
			if math.Abs(angDiff(t.Trk, e.F.RwyHdg(rwy))) > 90 {
				rwy = e.F.Other(rwy)
			}
			say(svcTower, "runway "+rwy+", "+e.windText()+"cleared for takeoff")
			pilot("cleared for takeoff runway " + rwy + ", " + c.call)
		case "away":
			if was != "roll" {
				continue
			}
			svc = svcTower
			say(svcTower, "contact "+e.F.Name+" Approach, "+mhz(e.F.Freqs(svcApproach)[:1])+", good day")
			pilot(mhz(e.F.Freqs(svcApproach)[:1]) + ", " + c.call)
		case "final":
			svc = svcTower
			rwy := arr
			if leg, _ := t.Leg(e.F, rwy); leg != "final" {
				rwy = e.F.Other(rwy)
			}
			_, d := t.Leg(e.F, rwy)
			if taken := e.runwayTaken(p, t); was == "wait" {
				if c.stage = "wait"; !taken {
					c.stage = "final"
					say(svcTower, "runway "+rwy+", "+e.windText()+"cleared to land")
					pilot("cleared to land runway " + rwy + ", " + c.call)
				}
				continue
			}
			pilot(tower + ", " + c.call + ", " + strings.Replace(miles(d), "miles", "mile", 1) + " final runway " + rwy)
			if e.runwayTaken(p, t) {
				say(svcTower, "continue approach runway "+rwy+", traffic on the runway")
				pilot("continue approach, " + c.call)
				c.stage = "wait"
			} else {
				say(svcTower, "runway "+rwy+", "+e.windText()+"cleared to land")
				pilot("cleared to land runway " + rwy + ", " + c.call)
			}
		case "clear":
			if was != "landed" {
				continue
			}
			svc = svcGround
			via := ""
			if r := e.F.RouteTo(t.Pos, e.F.Parking); r != nil && len(r.Via) > 0 {
				via = " via " + list(r.Via)
			}
			pilot(ground + ", " + c.call + ", runway vacated")
			say(svcGround, "taxi to parking"+via)
			pilot("taxi to parking" + via + ", " + c.call)
		}
	}
	return
}

func helo(typ string) bool { return spokenType(typ) == "helicopter" }

// runwayTaken dit si la piste est promise à un autre, joueur compris.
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

// chatStage résume ce que fait un avion ; "" : rien à dire.
func (e *Engine) chatStage(t *Track, c *chatState) string {
	onRwy := t.onRunway(e.F)
	switch {
	case onRwy && (c.stage == "final" || c.stage == "wait" || c.stage == "landed"):
		return "landed"
	case onRwy && t.GS > 15:
		return "roll"
	case onRwy:
		return ""
	case t.Ground && c.stage == "landed":
		return "clear"
	case t.Ground && c.stage == "" && t.GS > 6 && t.Pos.Sub(c.parked).Len() > 30:
		if _, a := e.F.Rel(e.F.RwyA, t.Pos); math.Abs(a) < 150 {
			return ""
		}
		return "taxi"
	case t.Ground:
		return ""
	case c.stage == "roll" && t.agl(e.F) > 500:
		return "away"
	}
	for _, r := range []string{e.F.RwyA, e.F.RwyB} {
		if l, d := t.Leg(e.F, r); l == "final" && d < 5*nm && d > 0.7*nm && t.VS < 300 && t.GS < 260 {
			return "final"
		}
	}
	return ""
}

// ---- Côté application ----------------------------------------------------

// ambiance joue ces échanges quand la fréquence est libre. Un message pour le
// joueur, ou sa propre émission, les coupe.
func (a *App) ambiance() {
	for range time.Tick(time.Second) {
		a.mu.Lock()
		if !a.cfg.Chatter || a.sh != nil || a.paused || a.e.Tr.Own == nil {
			a.mu.Unlock()
			continue
		}
		svc, l := a.e.chatter()
		epoch, e := a.epoch, a.e
		busy := func() bool {
			return a.rxSvc != "" || len(a.speech) > 0 || a.talking || a.calibRec > 0 || a.epoch != epoch || a.e != e
		}
		p := *a.own()
		p.Svc = svc
		quiet := time.Since(a.own().lastAt) > 6*time.Second && time.Since(a.own().talkAt) > 6*time.Second
		if len(l) == 0 || a.syn == nil || busy() || !quiet || !a.reaches(&p) {
			a.mu.Unlock()
			continue
		}
		syn, c := a.syn, a.cfg
		a.mu.Unlock()
		for _, x := range l {
			pcm, rate := syn.Say(spoken(x.Text), x.Voice, float32(c.Speed)*1.05)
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
