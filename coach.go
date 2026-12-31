package main

import (
	"fmt"
	"math"
	"sort"
	"time"
)

// Instructor: a spoken review once the aircraft has stopped after a flight, also
// written in the debriefing. It only judges what Ogma measures: radio, approach,
// touchdown and weapon releases.

const byCoach = "Instructeur"

// approach describes the last final: the last three miles.
type approach struct {
	lo, hi float64 // ground speeds
	drop   float64 // steepest descent, ft/min
	off    float64 // largest centreline deviation between 2 miles and the threshold, metres
	n      int
}

// coachState tracks the current flight.
type coachState struct {
	air  time.Time // airborne since
	flew bool      // a real flight took place, not commented on yet
	stop time.Time // stopped since
	app  approach
	shot int // passes graded before the flight
}

// coachTick is called every second (lock held).
func (a *App) coachTick(o *Track, now time.Time) {
	c := &a.coach
	if o == nil {
		return
	}
	if !o.Ground {
		if c.air.IsZero() {
			c.air = now
			if a.book != nil && !c.flew {
				c.shot = len(a.book.l)
			}
		}
		c.stop = time.Time{}
		if now.Sub(c.air) > 2*time.Minute {
			c.flew = true
		}
		a.watchApproach(o)
		return
	}
	c.air = time.Time{}
	if !c.flew || o.GS > 3 || o.onRunway(a.e.F) {
		c.stop = time.Time{}
		return
	}
	if c.stop.IsZero() {
		c.stop = now
		return
	}
	if now.Sub(c.stop) < 20*time.Second || a.talking || len(a.speech) > 0 {
		return
	}
	c.flew = false
	f := a.fl
	if f == nil || f.Said == 0 {
		return
	}
	en, fr := a.coachText(f)
	c.app = approach{}
	f.Coach, f.dirty = fr, true
	if !a.cfg.Coach {
		return
	}
	a.logLine("info", "Instructeur : "+join(fr, " "), "")
	say := join(en, " ")
	if a.syn != nil && a.syn.fr != nil {
		say = join(fr, " ")
	}
	if a.syn != nil {
		select {
		case a.speech <- speech{text: say, who: byCoach, epoch: a.epoch, by: byCoach}:
		default:
		}
	}
}

func (a *App) watchApproach(o *Track) {
	c, e := &a.coach, a.e
	for _, r := range []string{e.F.RwyA, e.F.RwyB} {
		l, d := o.Leg(e.F, r)
		if l != "final" || d > 3*nm || math.Abs(angDiff(o.Trk, e.F.RwyHdg(r))) > 20 {
			continue
		}
		p := &c.app
		if p.n == 0 || d > 2.8*nm {
			*p = approach{lo: o.GS, hi: o.GS}
		}
		p.n++
		p.lo, p.hi = math.Min(p.lo, o.GS), math.Max(p.hi, o.GS)
		p.drop = math.Min(p.drop, o.VS)
		if _, x := e.F.Rel(r, o.Pos); d < 2*nm {
			p.off = math.Max(p.off, math.Abs(x))
		}
	}
}

func join(l []string, sep string) string {
	s := ""
	for i, x := range l {
		if i > 0 {
			s += sep
		}
		s += x
	}
	return s
}

// coachFaults: advice for each radio fault, in English and in French.
var coachFaults = map[string][2]string{
	"incompris":       {"Use short phrases: station, callsign, request.", "Fais des phrases courtes : station, indicatif, demande."},
	"indicatif":       {"Say your callsign on every call.", "Dis ton indicatif à chaque message."},
	"collationnement": {"Read back the runway, the clearance, headings and altitudes.", "Répète la piste, l'autorisation, les caps et les altitudes."},
	"mots":            {"Use affirm, roger and wilco instead of yes and okay.", "Dis affirm, roger et wilco plutôt que yes et OK."},
	"station":         {"On the first call, name the station you are calling.", "Au premier appel, nomme la station que tu appelles."},
	"long":            {"Keep your calls shorter.", "Fais des messages plus courts."},
}

// coachText writes the review, from the most general to the advice for next time.
func (a *App) coachText(f *Flight) (en, fr []string) {
	add := func(e, s string) { en, fr = append(en, e), append(fr, s) }
	word := func(v float64) (string, string) {
		switch {
		case v >= 9:
			return "Very good radio work", "Très bonne radio"
		case v >= 7:
			return "Good radio work", "Bonne radio"
		case v >= 5:
			return "Your radio work needs practice", "La radio est à travailler"
		}
		return "Your radio work needs a lot of practice", "La radio est à reprendre"
	}
	we, wf := word(f.Score)
	add(fmt.Sprintf("Debrief. %s: %.0f out of 10 over %d calls.", we, f.Score, f.Said), fmt.Sprintf("Débriefing. %s : %.0f sur 10, sur %d messages.", wf, f.Score, f.Said))

	r := analyse(f)
	if s := r.slowest(); s != nil {
		for _, l := range legs {
			if l.key == s.Key {
				add(fmt.Sprintf("You answered slower %s: %.0f seconds, against %.0f on the whole flight.", l.in, s.React, r.React), fmt.Sprintf("Tu réponds plus lentement %s : %.0f secondes, contre %.0f sur tout le vol.", l.at, s.React, r.React))
			}
		}
	} else if r.NR >= 3 && r.React > 6 {
		add(fmt.Sprintf("Your answers take %.0f seconds, aim for three.", r.React), fmt.Sprintf("Tes réponses viennent après %.0f secondes, vise trois.", r.React))
	}
	if r.Mute > 1 {
		add(fmt.Sprintf("%d instructions got no answer.", r.Mute), fmt.Sprintf("%d consignes sont restées sans réponse.", r.Mute))
	}

	fault := ""
	keys := []string{}
	for k := range f.Faults {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if f.Faults[keys[i]] != f.Faults[keys[j]] {
			return f.Faults[keys[i]] > f.Faults[keys[j]]
		}
		return keys[i] < keys[j]
	})
	if len(keys) > 0 && f.Faults[keys[0]] > 1 {
		fault = keys[0]
	}

	next := [2]string{"Nothing to correct, keep it up.", "Rien à corriger, continue comme ça."}
	if p := a.coach.app; p.n >= 10 {
		spread := p.hi - p.lo
		switch {
		case p.drop < -1800:
			add(fmt.Sprintf("On final, your descent reached %d feet per minute, which is steep.", round(-p.drop, 100)), fmt.Sprintf("En finale, ta descente a atteint %d pieds par minute, c'est beaucoup.", round(-p.drop, 100)))
			next = [2]string{"Next time, start your descent earlier and hold a three degree path.", "La prochaine fois, descends plus tôt et garde une pente de 3 degrés."}
		case spread > 45:
			add(fmt.Sprintf("On final, your speed varied by %d knots.", round(spread, 5)), fmt.Sprintf("En finale, ta vitesse a varié de %d nœuds.", round(spread, 5)))
			next = [2]string{"Next time, be at approach speed by three miles.", "La prochaine fois, sois à ta vitesse d'approche dès 3 milles."}
		case p.off > 180:
			add(fmt.Sprintf("On final, you were up to %d meters off the centerline.", round(p.off, 10)), fmt.Sprintf("En finale, tu t'es écarté de l'axe jusqu'à %d mètres.", round(p.off, 10)))
			next = [2]string{"Next time, line up earlier.", "La prochaine fois, aligne-toi plus tôt."}
		default:
			add("Your final approach was stable.", "Ta finale était stable.")
		}
	}
	if n := len(f.touch); n > 0 {
		t := f.touch[n-1]
		switch {
		case t.vs < -900:
			add(fmt.Sprintf("The touchdown was hard, about %d feet per minute.", round(-t.vs, 50)), fmt.Sprintf("Le toucher était dur, environ %d pieds par minute.", round(-t.vs, 50)))
		case t.far > 900:
			add(fmt.Sprintf("You landed long, %d meters past the threshold.", round(t.far, 50)), fmt.Sprintf("Tu t'es posé long, à %d mètres du seuil.", round(t.far, 50)))
		default:
			add(fmt.Sprintf("Good touchdown, %d meters past the threshold.", round(t.far, 50)), fmt.Sprintf("Bon toucher, à %d mètres du seuil.", round(t.far, 50)))
		}
	}
	if a.book != nil && len(a.book.l) > a.coach.shot {
		best, n := math.Inf(1), 0
		for _, s := range a.book.l[a.coach.shot:] {
			best, n = math.Min(best, s.M), n+1
		}
		add(fmt.Sprintf("On the range, %d scored passes, best %d meters.", n, int(math.Round(best))), fmt.Sprintf("Au champ de tir, %d passes notées, la meilleure à %d mètres.", n, int(math.Round(best))))
	}
	if fault != "" {
		if x, ok := coachFaults[fault]; ok {
			next = x
		}
	}
	add("One thing for next time. "+next[0], "Un point pour la prochaine fois. "+next[1])
	return
}
