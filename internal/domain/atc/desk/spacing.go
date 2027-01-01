package desk

import (
	"fmt"
	"math"
	"strings"

	"ogma/internal/config"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// Spacing keeps aircraft apart: traffic reports, sequence, runway occupied.
type Spacing struct {
	*State
	Radio *Radio
}

// Sequence counts the aircraft ahead, in the same pattern.
func (e *Spacing) Sequence(p *model.Pilot, rwy string, own float64) (n int, ahead *traffic.Track, gap float64) {
	n = 1
	for _, t := range e.Others(p) {
		l, d := t.Leg(e.F, rwy)
		if l == "" || t.GS < 50 || d >= own && !(d < own+config.Spacing.ClearedAhead && l == "final" && e.PeerIn(t, model.PhCleared)) {
			continue
		}
		n++
		if ahead == nil || own-d < gap {
			ahead, gap = t, own-d
		}
	}
	return
}

func (e *Spacing) RunwayBusy(p *model.Pilot) *traffic.Track {
	if t := e.Holder(); t != nil {
		return t
	}
	for _, t := range e.Others(p) {
		if t.OnRunway(e.F) {
			return t
		}
	}
	return nil
}

func (e *Spacing) FollowText(n int, t *traffic.Track, rwy string) string {
	if t == nil {
		return "number 1"
	}
	l, d := t.Leg(e.F, rwy)
	where := model.FinalText(t, d)
	if l != "final" {
		where = t.Kind().Spoken + " on " + l
	}
	return fmt.Sprintf("number %d, follow %s", n, where)
}

var ReTold = phrase.RegexpMust(`\breport(?:ing)?\b`)

// Truly says whether the aircraft's position confirms the report.
func (e *Spacing) Truly(p *model.Pilot, q *nlu.Parsed) bool {
	o := e.Track(p)
	if o == nil {
		return false
	}
	switch q.Intent {
	case "downwind", "base", "final":
		if o.Ground || p.Rwy == "" {
			return false
		}
		leg, _ := o.Leg(e.F, p.Rwy)
		return leg == q.Intent && !ReWill.MatchString(q.Norm)
	case "ready", "lineup":
		return o.Ground && !ReTold.MatchString(q.Norm) && o.Pos.Sub(e.HoldPos(p, e.Dep(p))).Len() < config.Taxi.AtHold
	case "airborne":
		return !o.Ground
	case "vacated":
		return o.Ground && !o.OnRunway(e.F) && p.Phase == model.PhRollout
	case "position":
		pt := e.F.Point(q.Point)
		return pt != nil && o.Pos.Sub(pt.Pos).Len() < config.Circuit.Reached
	}
	return false
}

var ReWill = phrase.RegexpMust(`\b(will|join\w*|report|roger|wilco|call you|next|copy)\b`)

// Aligned says whether the aircraft is lined up and almost stopped. Without a
// position, give it time to do so.
func (e *Spacing) Aligned(p *model.Pilot) bool {
	o := e.Track(p)
	if o == nil {
		return e.Now().Sub(p.LastAt) > config.Runway.LineupTime
	}
	if !o.OnRunway(e.F) || o.GS > 20 || e.Turning(p, o) {
		return false
	}
	return math.Abs(geo.AngDiff(o.Trk, e.F.RwyHdg(p.Rwy))) <= 25 || e.Now().Sub(p.LastAt) > config.Runway.LineupTime && o.GS < 3
}

// Squeeze returns the aircraft on final that turning now would conflict with.
func (e *Spacing) Squeeze(p *model.Pilot, o *traffic.Track) *traffic.Track {
	d, c := e.F.Rel(p.Rwy, o.Pos)
	turn := math.Max(d, config.Spacing.ShortestTurn)
	mine := o.Eta((turn - d) + math.Abs(c) + turn)
	for _, t := range e.Others(p) {
		if l, td := t.Leg(e.F, p.Rwy); l == "final" {
			if s := t.Eta(td); s > mine-60 && s < mine+45 {
				return t
			}
		}
	}
	return nil
}

func (e *Spacing) ClearText(p *model.Pilot) string {
	switch p.Kind {
	case "tg":
		return "cleared touch and go"
	case "low":
		return "cleared low approach"
	}
	if p.Cable {
		return e.CableText() + ", cleared to land"
	}
	return "cleared to land"
}

// HeadOn spots an aircraft on final for the opposite runway, or that has just taken off from it.
func (e *Spacing) HeadOn(p *model.Pilot) *traffic.Track {
	for _, t := range e.Others(p) {
		if l, d := t.Leg(e.F, e.F.Other(p.Rwy)); l == "final" && t.Eta(d) < 120 {
			return t
		}
		d, c := e.F.Rel(p.Rwy, t.Pos)
		if !t.Ground && d > -e.F.Length && d < config.Spacing.Opposite && math.Abs(c) < 800 && t.Agl(e.F) < 1500 && math.Abs(geo.AngDiff(t.Trk, e.F.RwyHdg(p.Rwy))) > 150 {
			return t
		}
	}
	return nil
}

func (e *Spacing) Turn(o *traffic.Track, h float64) string {
	x := geo.AngDiff(h, o.Trk)
	switch {
	case x > 8:
		return "turn right heading " + e.Mag(h)
	case x < -8:
		return "turn left heading " + e.Mag(h)
	}
	return "continue heading " + e.Mag(h)
}

// ---- Traffic information -------------------------------------------------

func (e *Spacing) TrafficText(o, t *traffic.Track) string {
	v := t.Pos.Sub(o.Pos)
	alt := "same altitude"
	if x := t.AltFt - o.AltFt; math.Abs(x) >= 300 {
		w := "above"
		if x < 0 {
			w = "below"
		}
		alt = fmt.Sprintf("%d feet %s", phrase.Round(math.Abs(x), 100), w)
	}
	dir := ""
	switch x := math.Abs(geo.AngDiff(t.Trk, o.Trk)); {
	case t.GS < 20:
	case x > 140:
		dir = "opposite direction, "
	case x < 40:
		dir = "same direction, "
	default:
		dir = "crossing, "
	}
	return fmt.Sprintf("traffic %s, %s, %s%s", phrase.Clock(v.Hdg(), o.Trk), phrase.Miles(v.Len()), dir, alt)
}

func (e *Spacing) near(p *model.Pilot) []*traffic.Track {
	o := e.Track(p)
	var l []*traffic.Track
	for _, t := range e.Others(p) {
		if t.Ground && !t.OnRunway(e.F) || t.Pos.Sub(e.F.Center()).Len() > config.Spacing.Listed {
			continue
		}
		if !t.Ground && o != nil && math.Abs(t.AltFt-o.AltFt) > 6000 && t.AltFt > 8000 {
			continue
		}
		l = append(l, t)
	}
	return l
}

func (e *Spacing) TrafficReport(p *model.Pilot) string {
	if !e.Tr.SeesOthers {
		return "traffic information not available, maintain own lookout"
	}
	l := e.near(p)
	if len(l) == 0 {
		return "no reported traffic"
	}
	o := e.Track(p)
	var s []string
	for i, t := range l {
		if i == 3 {
			break
		}
		switch {
		case t.Ground:
			s = append(s, t.Kind().Spoken+" on the runway")
		case o != nil && !o.Ground:
			s = append(s, e.TrafficText(o, t))
		default:
			v := t.Pos.Sub(e.F.Center())
			s = append(s, fmt.Sprintf("%s %s %s of the field, %d feet", t.Kind().Spoken, phrase.Miles(v.Len()), phrase.Cardinal(v.Hdg()), phrase.Round(math.Max(t.AltFt, 100), 100)))
		}
	}
	return strings.Join(s, ", ")
}

func (e *Spacing) TrafficTail(p *model.Pilot) string {
	n := 0
	for _, t := range e.near(p) {
		if !t.Ground {
			n++
		}
	}
	switch n {
	case 0:
		return ""
	case 1:
		return ", one aircraft in the zone"
	}
	return fmt.Sprintf(", %d aircraft in the zone", n)
}

// cpa returns the time (s) and the separations at the closest point of approach.
func cpa(a, b *traffic.Track, trk, vs float64) (t, horiz, vert float64) {
	v := geo.DirVec(b.Trk).Mul(b.GS * geo.Kt).Sub(geo.DirVec(trk).Mul(a.GS * geo.Kt))
	r := b.Pos.Sub(a.Pos)
	if q := v.Dot(v); q > 1 {
		t = geo.Clamp(-r.Dot(v)/q, 0, 120)
	}
	return t, r.Add(v.Mul(t)).Len(), math.Abs((b.AltFt - a.AltFt) + (b.VS-vs)/60*t)
}

func (e *Spacing) Conflicts(p *model.Pilot, o *traffic.Track) {
	now := e.Now()
	for _, t := range e.Others(p) {
		if t.Ground {
			continue
		}
		dist := t.Pos.Sub(o.Pos).Len()
		// Formation: same velocity vector, very close, for a sustained time.
		if dist < config.Spacing.Formation && math.Abs(t.GS-o.GS) < config.Spacing.FormationSpeed && math.Abs(geo.AngDiff(t.Trk, o.Trk)) < config.Spacing.FormationTrack && math.Abs(t.AltFt-o.AltFt) < config.Spacing.FormationAltitude {
			if p.Mates[t.ID].IsZero() && p.Phase != model.PhPattern && p.Phase != model.PhCleared {
				p.Mates[t.ID] = now
			}
		} else if dist > config.Spacing.FormationBreak {
			delete(p.Mates, t.ID)
		}
		tm, h, v := cpa(o, t, o.Trk, o.VS)
		if dist > config.Spacing.Watched || now.Sub(p.Visual[t.ID]) < config.Spacing.InSight {
			continue
		}
		if tm < config.Spacing.AlertTime && h < config.Spacing.AlertMiss && v < config.Spacing.AlertAltitude && tm > 0 && now.Sub(p.Told["!"+t.ID]) > config.Spacing.AlertEvery {
			p.Told["!"+t.ID], p.Told[t.ID], p.Adv = now, now, t.ID
			e.Radio.Say(p, "", "", "traffic alert, %s, %s", e.TrafficText(o, t), e.avoid(p, o, t))
			continue
		}
		if tm < config.Spacing.AdvisoryTime && h < config.Spacing.AdvisoryMiss && v < config.Spacing.AdvisoryAltitude && tm > 0 && now.Sub(p.Told[t.ID]) > config.Spacing.AdvisoryEvery {
			p.Told[t.ID], p.Adv = now, t.ID
			e.Radio.Say(p, "", "", "%s, %s, report in sight", e.TrafficText(o, t), t.Kind().Spoken)
		}
	}
}

// avoid says what to do about a dangerous traffic. Flight information gives no orders.
func (e *Spacing) avoid(p *model.Pilot, o, t *traffic.Track) string {
	if p.Svc == station.Info {
		return "avoid at your discretion"
	}
	return e.escape(p, o, t)
}

// escape picks the manoeuvre that moves furthest away from all nearby traffic.
// Descending is never offered, because of the relief.
func (e *Spacing) escape(p *model.Pilot, o, threat *traffic.Track) string {
	type opt struct {
		text     string
		trk, vs  float64
		terrainy bool
	}
	opts := []opt{
		{"climb immediately", o.Trk, 2500, false},
		{"turn right immediately heading " + e.Mag(o.Trk+45), o.Trk + 45, 0, true},
		{"turn left immediately heading " + e.Mag(o.Trk-45), o.Trk - 45, 0, true},
	}
	best, bv := opts[0], -1.0
	for _, x := range opts {
		if x.terrainy && !e.safeTurn(o, x.trk) {
			continue
		}
		m := math.Inf(1)
		for _, t := range e.Others(p) {
			if t.Ground || t.Pos.Sub(o.Pos).Len() > config.Spacing.EscapeCheck {
				continue
			}
			_, h, v := cpa(o, t, x.trk, x.vs)
			m = math.Min(m, h/geo.Nm+v/1000)
		}
		if m > bv+0.05 {
			best, bv = x, m
		}
	}
	return best.text
}

// safeTurn refuses a turn towards the mountainous inland at low altitude.
func (e *Spacing) safeTurn(o *traffic.Track, trk float64) bool {
	if e.F.Flat {
		return true
	}
	if o.Agl(e.F) > 10000 {
		return true
	}
	if !e.F.VecA {
		return false
	}
	d, _ := e.F.Rel(e.F.RwyA, o.Pos.Add(geo.DirVec(trk).Mul(config.Spacing.LookAhead)))
	return d > 0
}

// FlightTail completes a clearance given to the whole flight.
func (e *Spacing) FlightTail(p *model.Pilot, what string) string {
	if p.Flight < 2 || p.Split {
		return ""
	}
	switch what {
	case "takeoff":
		return fmt.Sprintf(", flight of %s, 20 seconds in trail", phrase.Small(p.Flight))
	case "break":
		return ", 5 seconds break interval"
	}
	return fmt.Sprintf(", flight of %s", phrase.Small(p.Flight))
}

// ---- Runway wrongly occupied -------------------------------------------------

// Beside: an aircraft of the same type, stopped on the runway next to or behind
// the pilot, is a companion waiting to take off with them, even if the pilot did
// not announce a formation. Ahead of them, it blocks the take-off.
func (e *Spacing) Beside(p *model.Pilot, t *traffic.Track, rwy string) bool {
	o := e.Track(p)
	if o == nil || p.Split || !o.Ground || !o.OnRunway(e.F) || t.GS > 5 || o.Type == "" || !t.Alike(o) || e.PeerIn(t, model.PhLineup, model.PhTakeoff, model.PhRollout) {
		return false
	}
	mine, _ := e.F.Rel(rwy, o.Pos)
	his, _ := e.F.Rel(rwy, t.Pos)
	if mine-his > 100 || t.Pos.Sub(o.Pos).Len() > 1000 {
		return false
	}
	p.Mates[t.ID] = e.Now().Add(-config.Spacing.MatesSince) // and it stays a companion once airborne
	return true
}

func (e *Spacing) CableText() string {
	if e.F.Length < config.Runway.Long {
		return "no cable at this field"
	}
	return "approach end cable indicates up"
}

// Traffic density around the aircraft.
const (
	DenLight = iota
	denMedium
	DenHeavy
)

func (e *Spacing) Density(p *model.Pilot, o *traffic.Track) int {
	if !e.Tr.SeesOthers {
		return DenLight // positions unavailable: it is considered alone
	}
	n := 0
	for _, t := range e.Others(p) {
		if t.Ground {
			continue
		}
		switch d := t.Pos.Sub(o.Pos).Len(); {
		case d < config.Spacing.Close:
			n += 3 // two close echoes are easily confused
		case d < config.Spacing.Medium:
			n++
		}
	}
	switch {
	case n >= 8:
		return DenHeavy
	case n >= 3:
		return denMedium
	}
	return DenLight
}
