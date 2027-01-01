package radio

import (
	"fmt"
	"math"
	"sort"
	"time"

	"ogma/internal/app/core"
	"ogma/internal/app/logs"
	"ogma/internal/config"
	"ogma/internal/domain/analysis"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/traffic"
)

// Coach is the instructor.
type Coach struct {
	*core.Base
	Session *logs.Session
	Reviews *logs.Reviews
	Scores  *Scores
}

// CoachTick is called every second (lock held).
func (a *Coach) CoachTick(o *traffic.Track, now time.Time) {
	c := &a.Reviews.Coach
	if o == nil {
		return
	}
	if !o.Ground {
		if c.Air.IsZero() {
			c.Air = now
			if a.Scores.Book != nil && !c.Flew {
				c.Shot = len(a.Scores.Book.L)
			}
		}
		c.Stop = time.Time{}
		if now.Sub(c.Air) > config.Crew.DebriefAir {
			c.Flew = true
		}
		a.watchApproach(o)
		return
	}
	c.Air = time.Time{}
	if !c.Flew || o.GS > 3 || o.OnRunway(a.E.F) {
		c.Stop = time.Time{}
		return
	}
	if c.Stop.IsZero() {
		c.Stop = now
		return
	}
	if now.Sub(c.Stop) < config.Crew.DebriefStop || a.Talking || len(a.Speech) > 0 {
		return
	}
	c.Flew = false
	f := a.Session.Fl
	if f == nil || f.Said == 0 {
		return
	}
	en, fr := a.coachText(f)
	c.App = analysis.Approach{}
	f.Coach, f.Dirty = fr, true
	if !a.Cfg.Coach {
		return
	}
	a.LogLine("info", "Instructeur : "+analysis.Join(fr, " "), "")
	say := analysis.Join(en, " ")
	if a.Syn != nil && a.Syn.HasFrench() {
		say = analysis.Join(fr, " ")
	}
	if a.Syn != nil {
		select {
		case a.Speech <- core.Speech{Text: say, Who: analysis.ByCoach, Epoch: a.Epoch, By: analysis.ByCoach}:
		default:
		}
	}
}

func (a *Coach) watchApproach(o *traffic.Track) {
	c, e := &a.Reviews.Coach, a.E
	for _, r := range []string{e.F.RwyA, e.F.RwyB} {
		l, d := o.Leg(e.F, r)
		if l != "final" || d > config.Crew.FinalFrom || math.Abs(geo.AngDiff(o.Trk, e.F.RwyHdg(r))) > 20 {
			continue
		}
		p := &c.App
		if p.N == 0 || d > config.Crew.FinalFull {
			*p = analysis.Approach{Lo: o.GS, Hi: o.GS}
		}
		p.N++
		p.Lo, p.Hi = math.Min(p.Lo, o.GS), math.Max(p.Hi, o.GS)
		p.Drop = math.Min(p.Drop, o.VS)
		if _, x := e.F.Rel(r, o.Pos); d < config.Crew.AxisFrom {
			p.Off = math.Max(p.Off, math.Abs(x))
		}
	}
}

// coachText writes the review, from the most general to the advice for next time.
func (a *Coach) coachText(f *analysis.Flight) (en, fr []string) {
	t := &coachReview{}
	we, wf := radioGrade(f.Score)
	t.add(fmt.Sprintf("Debrief. %s: %.0f out of 10 over %d calls.", we, f.Score, f.Said), fmt.Sprintf("Débriefing. %s : %.0f sur 10, sur %d messages.", wf, f.Score, f.Said))
	reviewAnswers(t, f)
	next := [2]string{"Nothing to correct, keep it up.", "Rien à corriger, continue comme ça."}
	if p := a.Reviews.Coach.App; p.N >= 10 {
		if x := reviewFinal(t, p); x[0] != "" {
			next = x
		}
	}
	reviewTouch(t, f)
	a.reviewRange(t)
	if x, ok := analysis.CoachFaults[worstFault(f)]; ok {
		next = x
	}
	t.add("One thing for next time. "+next[0], "Un point pour la prochaine fois. "+next[1])
	return t.en, t.fr
}

// radioGrade comments on the score out of ten.
func radioGrade(v float64) (en, fr string) {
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

// reviewAnswers comments on the time to answer, and on the instructions left without answer.
func reviewAnswers(t *coachReview, f *analysis.Flight) {
	r := analysis.Analyse(f)
	if s := r.Slowest(); s != nil {
		for _, l := range analysis.Legs {
			if l.Key == s.Key {
				t.add(fmt.Sprintf("You answered slower %s: %.0f seconds, against %.0f on the whole flight.", l.In, s.React, r.React), fmt.Sprintf("Tu réponds plus lentement %s : %.0f secondes, contre %.0f sur tout le vol.", l.At, s.React, r.React))
			}
		}
	} else if r.NR >= 3 && r.React > 6 {
		t.add(fmt.Sprintf("Your answers take %.0f seconds, aim for three.", r.React), fmt.Sprintf("Tes réponses viennent après %.0f secondes, vise trois.", r.React))
	}
	if r.Mute > 1 {
		t.add(fmt.Sprintf("%d instructions got no answer.", r.Mute), fmt.Sprintf("%d consignes sont restées sans réponse.", r.Mute))
	}
}

// worstFault returns the most frequent fault, empty if none came back.
func worstFault(f *analysis.Flight) string {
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
		return keys[0]
	}
	return ""
}

// reviewFinal comments on the final approach and returns the advice for next time, empty if
// it was stable.
func reviewFinal(t *coachReview, p analysis.Approach) (next [2]string) {
	spread := p.Hi - p.Lo
	switch {
	case p.Drop < -1800:
		t.add(fmt.Sprintf("On final, your descent reached %d feet per minute, which is steep.", phrase.Round(-p.Drop, 100)), fmt.Sprintf("En finale, ta descente a atteint %d pieds par minute, c'est beaucoup.", phrase.Round(-p.Drop, 100)))
		return [2]string{"Next time, start your descent earlier and hold a three degree path.", "La prochaine fois, descends plus tôt et garde une pente de 3 degrés."}
	case spread > 45:
		t.add(fmt.Sprintf("On final, your speed varied by %d knots.", phrase.Round(spread, 5)), fmt.Sprintf("En finale, ta vitesse a varié de %d nœuds.", phrase.Round(spread, 5)))
		return [2]string{"Next time, be at approach speed by three miles.", "La prochaine fois, sois à ta vitesse d'approche dès 3 milles."}
	case p.Off > 180:
		t.add(fmt.Sprintf("On final, you were up to %d meters off the centerline.", phrase.Round(p.Off, 10)), fmt.Sprintf("En finale, tu t'es écarté de l'axe jusqu'à %d mètres.", phrase.Round(p.Off, 10)))
		return [2]string{"Next time, line up earlier.", "La prochaine fois, aligne-toi plus tôt."}
	default:
		t.add("Your final approach was stable.", "Ta finale était stable.")
	}
	return
}

// reviewTouch comments on the last touchdown.
func reviewTouch(t *coachReview, f *analysis.Flight) {
	n := len(f.Touch)
	if n == 0 {
		return
	}
	x := f.Touch[n-1]
	switch {
	case x.Vs < -900:
		t.add(fmt.Sprintf("The touchdown was hard, about %d feet per minute.", phrase.Round(-x.Vs, 50)), fmt.Sprintf("Le toucher était dur, environ %d pieds par minute.", phrase.Round(-x.Vs, 50)))
	case x.Far > 900:
		t.add(fmt.Sprintf("You landed long, %d meters past the threshold.", phrase.Round(x.Far, 50)), fmt.Sprintf("Tu t'es posé long, à %d mètres du seuil.", phrase.Round(x.Far, 50)))
	default:
		t.add(fmt.Sprintf("Good touchdown, %d meters past the threshold.", phrase.Round(x.Far, 50)), fmt.Sprintf("Bon toucher, à %d mètres du seuil.", phrase.Round(x.Far, 50)))
	}
}

// reviewRange counts the passes on the range during the flight.
func (a *Coach) reviewRange(t *coachReview) {
	if a.Scores.Book == nil || len(a.Scores.Book.L) <= a.Reviews.Coach.Shot {
		return
	}
	best, n := math.Inf(1), 0
	for _, s := range a.Scores.Book.L[a.Reviews.Coach.Shot:] {
		best, n = math.Min(best, s.M), n+1
	}
	t.add(fmt.Sprintf("On the range, %d scored passes, best %d meters.", n, int(math.Round(best))), fmt.Sprintf("Au champ de tir, %d passes notées, la meilleure à %d mètres.", n, int(math.Round(best))))
}
