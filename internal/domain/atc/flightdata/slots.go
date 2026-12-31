package flightdata

import (
	"fmt"
	"math"
	"slices"
	"time"

	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/traffic"
)

// Slotter gives a time to each player when several use the airfield.
type Slotter struct {
	*desk.Desk

	Slots bool // slots between players
}

// Slots: when several players use the same airfield, ground gives each one a
// take-off time and approach an arrival time. A slot puts the aircraft in order;
// it delays nobody when the runway is free.

const (
	slotGap  = 2 * time.Minute // between two movements
	slotWake = 3 * time.Minute // behind a heavy aircraft
)

// slotMates iterates over the other players in contact with this airfield.
func (e *Slotter) slotMates(f func(x *desk.State, p *model.Pilot)) {
	for _, x := range e.Peers {
		if x == e.State || x.F != e.F {
			continue
		}
		for _, p := range x.Pilots {
			if p.Contacted && p.Phase != model.PhLeft && p.Phase != model.PhEnroute {
				f(x, p)
			}
		}
	}
}

// takeSlot books the first free slot from want onwards. A departure also keeps
// clear of arrivals; an arrival, already airborne, only of other arrivals.
func (e *Slotter) takeSlot(p *model.Pilot, want time.Time, arr bool) {
	var l []model.Slot
	e.slotMates(func(x *desk.State, q *model.Pilot) {
		if x.Slotted(q) && (!arr || q.Slot.Arr) {
			l = append(l, *q.Slot)
		}
	})
	slices.SortFunc(l, func(a, b model.Slot) int { return a.At.Compare(b.At) })
	o := e.Track(p)
	s := model.Slot{At: want, Arr: arr, Heavy: o != nil && o.Heavy(), F: e.F}
	gap := func(first model.Slot) time.Duration {
		if first.Heavy {
			return slotWake
		}
		return slotGap
	}
	up := func(t time.Time) time.Time { // whole minute, in mission time
		c := e.Clock(t)
		if r := c.Sub(c.Truncate(time.Minute)); r > 0 {
			return t.Add(time.Minute - r)
		}
		return t
	}
	s.At = up(s.At)
	for _, x := range l {
		if s.At.Sub(x.At) < gap(x) && x.At.Sub(s.At) < gap(s) {
			s.At = up(x.At.Add(gap(x)))
		}
	}
	p.Slot = &s
}

func (e *Slotter) slotClock(t time.Time) string { return e.Clock(t).Format("1504") }

// company: another player is departing from here or arriving.
func (e *Slotter) company(arr bool) (ok bool) {
	e.slotMates(func(x *desk.State, q *model.Pilot) {
		o := x.Tr.Own
		switch q.Phase {
		case model.PhInbound, model.PhPattern, model.PhCleared:
			ok = ok || arr && o != nil && !o.Ground
		case model.PhStart, model.PhTaxi, model.PhHold, model.PhLineup:
			ok = ok || !arr
		}
	})
	return
}

// depSlot gives or revises the departure slot, based on the time left.
func (e *Slotter) DepSlot(p *model.Pilot, need time.Duration) string {
	if !e.Slots || p.Circuits {
		return ""
	}
	want := e.Now().Add(need)
	if e.Slotted(p) && !p.Slot.Arr {
		if want.Sub(p.Slot.At) < 5*time.Minute {
			return ""
		}
		p.Slot = nil
		e.takeSlot(p, want, false)
		return "revised slot " + e.slotClock(p.Slot.At) + ", "
	}
	if !e.company(false) {
		return ""
	}
	e.takeSlot(p, want, false)
	return "slot " + e.slotClock(p.Slot.At) + ", time check " + e.slotClock(e.Now()) + ", "
}

// slotAhead: a player who is also ready, with an earlier slot, goes first.
func (e *Slotter) SlotAhead(p *model.Pilot) *traffic.Track {
	if !e.Slots || !e.Slotted(p) || p.Slot.Arr {
		return nil
	}
	if o := e.Track(p); o == nil || o.OnRunway(e.F) || p.Phase == model.PhLineup {
		return nil
	}
	var t *traffic.Track
	at := p.Slot.At
	e.slotMates(func(x *desk.State, q *model.Pilot) {
		if x.Slotted(q) && !q.Slot.Arr && q.Phase == model.PhHold && q.Pending == "takeoff" && q.Slot.At.Before(at) && x.Tr.Own != nil && x.Tr.Own.Ground && !x.Tr.Own.OnRunway(e.F) {
			t, at = x.Tr.Own, q.Slot.At
		}
	})
	return t
}

// slotAsk answers "say my slot" and "request new slot".
func (e *Slotter) SlotAsk(p *model.Pilot, q nlu.Parsed) {
	o := e.Track(p)
	air := o != nil && !o.Ground
	if !e.Slots {
		e.Say(p, "", "", "no slot required")
		return
	}
	if e.Slotted(p) && p.Slot.Arr == air {
		if reNewSlot.MatchString(q.Norm) && !air {
			at := p.Slot.At
			if n := e.Now(); n.After(at) {
				at = n
			}
			p.Slot = nil
			e.takeSlot(p, at.Add(5*time.Minute), false)
			e.Say(p, "", "", "revised slot %s, time check %s", e.slotClock(p.Slot.At), e.slotClock(e.Now()))
			return
		}
		w := "slot "
		if air {
			w = "expect approach at "
		}
		e.Say(p, "", "", "%s%s, time check %s", w, e.slotClock(p.Slot.At), e.slotClock(e.Now()))
		return
	}
	if !air && !p.Circuits && e.company(false) {
		need := 8 * time.Minute
		if p.Phase == model.PhTaxi || p.Phase == model.PhHold {
			need = 3 * time.Minute
		}
		e.takeSlot(p, e.Now().Add(need), false)
		e.Say(p, "", "", "slot %s, time check %s", e.slotClock(p.Slot.At), e.slotClock(e.Now()))
		return
	}
	e.Say(p, "", "", "no slot required")
}

var reNewSlot = phrase.RegexpMust(`\b(?:new|later|another|other|different|change|revised|unable|miss(?:ed)?|cannot|cant|delay\w*)\b`)

// slotTick announces the arrival time when another player is arriving too.
func (e *Slotter) SlotTick(p *model.Pilot, o *traffic.Track, quiet bool) {
	if !e.Slots || p.Phase != model.PhInbound || o.Ground || !quiet || p.Circuits || p.IFR.Talk || e.Slotted(p) && p.Slot.Arr {
		return
	}
	d := o.Pos.Sub(e.F.Center()).Len()
	eta := time.Duration(d/math.Max(o.GS, 75)+120) * time.Second
	if eta < 4*time.Minute || eta > 30*time.Minute || !e.company(true) {
		return
	}
	want := e.Now().Add(eta)
	e.takeSlot(p, want, true)
	s := "expect approach at " + e.slotClock(p.Slot.At) + ", time check " + e.slotClock(e.Now())
	if n := int(p.Slot.At.Sub(want).Minutes()); n >= 2 {
		s += fmt.Sprintf(", expect %d minutes delay", n)
	}
	e.Say(p, "", "", "%s", s)
}

type SlotView struct {
	Name string    `json:"name"`
	At   string    `json:"at"`
	Arr  bool      `json:"arr"`
	Hot  bool      `json:"hot"` // ready at the holding point
	In   int       `json:"in"`  // minutes left
	At0  string    `json:"field"`
	T    time.Time `json:"-"`
}
