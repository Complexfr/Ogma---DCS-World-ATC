package main

import (
	"fmt"
	"math"
	"slices"
	"time"
)

// Créneaux : quand plusieurs joueurs utilisent le même terrain, le sol donne à
// chacun une heure de décollage et l'approche une heure d'arrivée. Un créneau
// met les avions en ordre ; il ne retarde personne quand la piste est libre.

const (
	slotGap  = 2 * time.Minute  // entre deux mouvements
	slotWake = 3 * time.Minute  // derrière un avion lourd
	slotLate = 10 * time.Minute // au-delà, le créneau est perdu
)

type slot struct {
	at    time.Time
	arr   bool
	heavy bool
	f     *Airfield
}

// slotted : ce pilote compte encore pour les créneaux.
func (e *Engine) slotted(p *Pilot) bool {
	if !p.contacted || p.slot == nil || p.slot.f != e.F || e.Now().Sub(p.slot.at) > slotLate {
		return false
	}
	if p.slot.arr {
		return p.Phase == phInbound || p.Phase == phPattern || p.Phase == phCleared
	}
	return p.Phase == phNew || p.Phase == phStart || p.Phase == phTaxi || p.Phase == phHold || p.Phase == phLineup
}

// slotMates parcourt les autres joueurs en contact avec ce terrain.
func (e *Engine) slotMates(f func(x *Engine, p *Pilot)) {
	for _, x := range e.Peers {
		if x == e || x.F != e.F {
			continue
		}
		for _, p := range x.Pilots {
			if p.contacted && p.Phase != phLeft && p.Phase != phEnroute {
				f(x, p)
			}
		}
	}
}

// takeSlot réserve le premier créneau libre à partir de want. Un départ
// s'écarte aussi des arrivées ; une arrivée, déjà en l'air, des arrivées seules.
func (e *Engine) takeSlot(p *Pilot, want time.Time, arr bool) {
	var l []slot
	e.slotMates(func(x *Engine, q *Pilot) {
		if x.slotted(q) && (!arr || q.slot.arr) {
			l = append(l, *q.slot)
		}
	})
	slices.SortFunc(l, func(a, b slot) int { return a.at.Compare(b.at) })
	o := e.track(p)
	s := slot{at: want, arr: arr, heavy: o != nil && o.heavy(), f: e.F}
	gap := func(first slot) time.Duration {
		if first.heavy {
			return slotWake
		}
		return slotGap
	}
	up := func(t time.Time) time.Time { // minute entière, à l'heure de la mission
		c := e.clock(t)
		if r := c.Sub(c.Truncate(time.Minute)); r > 0 {
			return t.Add(time.Minute - r)
		}
		return t
	}
	s.at = up(s.at)
	for _, x := range l {
		if s.at.Sub(x.at) < gap(x) && x.at.Sub(s.at) < gap(s) {
			s.at = up(x.at.Add(gap(x)))
		}
	}
	p.slot = &s
}

func (e *Engine) slotClock(t time.Time) string { return e.clock(t).Format("1504") }

// company : un autre joueur part d'ici ou y arrive.
func (e *Engine) company(arr bool) (ok bool) {
	e.slotMates(func(x *Engine, q *Pilot) {
		o := x.Tr.Own
		switch q.Phase {
		case phInbound, phPattern, phCleared:
			ok = ok || arr && o != nil && !o.Ground
		case phStart, phTaxi, phHold, phLineup:
			ok = ok || !arr
		}
	})
	return
}

// depSlot donne ou revoit le créneau de départ, d'après le temps qu'il reste.
func (e *Engine) depSlot(p *Pilot, need time.Duration) string {
	if !e.Slots || p.Circuits {
		return ""
	}
	want := e.Now().Add(need)
	if e.slotted(p) && !p.slot.arr {
		if want.Sub(p.slot.at) < 5*time.Minute {
			return ""
		}
		p.slot = nil
		e.takeSlot(p, want, false)
		return "revised slot " + e.slotClock(p.slot.at) + ", "
	}
	if !e.company(false) {
		return ""
	}
	e.takeSlot(p, want, false)
	return "slot " + e.slotClock(p.slot.at) + ", time check " + e.slotClock(e.Now()) + ", "
}

// slotAhead : un joueur prêt lui aussi, au créneau plus proche, passe d'abord.
func (e *Engine) slotAhead(p *Pilot) *Track {
	if !e.Slots || !e.slotted(p) || p.slot.arr {
		return nil
	}
	if o := e.track(p); o == nil || o.onRunway(e.F) || p.Phase == phLineup {
		return nil
	}
	var t *Track
	at := p.slot.at
	e.slotMates(func(x *Engine, q *Pilot) {
		if x.slotted(q) && !q.slot.arr && q.Phase == phHold && q.Pending == "takeoff" && q.slot.at.Before(at) && x.Tr.Own != nil && x.Tr.Own.Ground && !x.Tr.Own.onRunway(e.F) {
			t, at = x.Tr.Own, q.slot.at
		}
	})
	return t
}

// slotAsk répond à « say my slot » et à « request new slot ».
func (e *Engine) slotAsk(p *Pilot, q Parsed) {
	o := e.track(p)
	air := o != nil && !o.Ground
	if !e.Slots {
		e.say(p, "", "", "no slot required")
		return
	}
	if e.slotted(p) && p.slot.arr == air {
		if reNewSlot.MatchString(q.Norm) && !air {
			at := p.slot.at
			if n := e.Now(); n.After(at) {
				at = n
			}
			p.slot = nil
			e.takeSlot(p, at.Add(5*time.Minute), false)
			e.say(p, "", "", "revised slot %s, time check %s", e.slotClock(p.slot.at), e.slotClock(e.Now()))
			return
		}
		w := "slot "
		if air {
			w = "expect approach at "
		}
		e.say(p, "", "", "%s%s, time check %s", w, e.slotClock(p.slot.at), e.slotClock(e.Now()))
		return
	}
	if !air && !p.Circuits && e.company(false) {
		need := 8 * time.Minute
		if p.Phase == phTaxi || p.Phase == phHold {
			need = 3 * time.Minute
		}
		e.takeSlot(p, e.Now().Add(need), false)
		e.say(p, "", "", "slot %s, time check %s", e.slotClock(p.slot.at), e.slotClock(e.Now()))
		return
	}
	e.say(p, "", "", "no slot required")
}

var reNewSlot = regexpMust(`\b(?:new|later|another|other|different|change|revised|unable|miss(?:ed)?|cannot|cant|delay\w*)\b`)

// slotTick annonce l'heure d'arrivée quand un autre joueur arrive aussi.
func (e *Engine) slotTick(p *Pilot, o *Track, quiet bool) {
	if !e.Slots || p.Phase != phInbound || o.Ground || !quiet || p.Circuits || p.IFR.Talk || e.slotted(p) && p.slot.arr {
		return
	}
	d := o.Pos.Sub(e.F.Center()).Len()
	eta := time.Duration(d/math.Max(o.GS, 75)+120) * time.Second
	if eta < 4*time.Minute || eta > 30*time.Minute || !e.company(true) {
		return
	}
	want := e.Now().Add(eta)
	e.takeSlot(p, want, true)
	s := "expect approach at " + e.slotClock(p.slot.at) + ", time check " + e.slotClock(e.Now())
	if n := int(p.slot.at.Sub(want).Minutes()); n >= 2 {
		s += fmt.Sprintf(", expect %d minutes delay", n)
	}
	e.say(p, "", "", "%s", s)
}

type slotView struct {
	Name string `json:"name"`
	At   string `json:"at"`
	Arr  bool   `json:"arr"`
	Hot  bool   `json:"hot"` // prêt au point d'arrêt
	In   int    `json:"in"`  // minutes restantes
	At0  string `json:"field"`
	t    time.Time
}

// slots liste les créneaux de tous les joueurs (verrou tenu).
func (s *Shared) slots() []slotView {
	l := []slotView{}
	for _, x := range s.seats {
		e := s.engine(x)
		for _, p := range e.Pilots {
			if e.Slots && e.slotted(p) {
				l = append(l, slotView{p.Callsign, e.clock(p.slot.at).Format("15:04"), p.slot.arr, p.Phase == phHold && p.Pending != "", int(math.Ceil(p.slot.at.Sub(e.Now()).Minutes())), e.F.Name, p.slot.at})
			}
		}
	}
	slices.SortFunc(l, func(a, b slotView) int { return a.t.Compare(b.t) })
	return l
}
