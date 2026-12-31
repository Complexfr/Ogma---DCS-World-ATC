package app

import (
	"fmt"
	"math"
	"slices"
	"time"

	"ogma/internal/domain/analysis"
	"ogma/internal/domain/atc/carrier"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/traffic"
)

// logEntry files an attempt and returns the qualification it earns.
func (a *App) logEntry(kind, field string, score float64, text string) {
	i := slices.IndexFunc(analysis.Qualifs, func(q analysis.Qualif) bool { return q.Kind == kind })
	now := time.Now()
	before := a.lb.State(analysis.Qualifs[i], now).Got != nil
	score = math.Round(math.Max(0, math.Min(10, score))*10) / 10
	a.lb.Add(analysis.LogEntry{At: now, Kind: kind, Plane: traffic.PlaneName(a.plane), Field: field, Score: score, Text: text})
	s := a.lb.State(analysis.Qualifs[i], now)
	a.note("vol", fmt.Sprintf("Carnet · %s · %s sur 10", analysis.Qualifs[i].Title, phrase.DecimalComma(score)), nil)
	if s.Got != nil && !before {
		a.note("vol", "Qualification obtenue : "+s.Title+".", nil)
		a.add("info", "Qualification obtenue : "+s.Title+".", "")
	}
}

// logTick tracks the leg (lock held). Only flights in DCS count.
func (a *App) logTick(now time.Time) {
	t := a.e.Carrier.Traps
	a.e.Carrier.Traps = nil
	if a.lb == nil || a.cfg.Source == "sim" {
		return
	}
	g, o, p := &a.leg, a.e.Tr.Own, a.own()
	if o == nil || p == nil {
		return
	}
	g.Ifr = g.Ifr || p.IFR.App != "" && !o.Ground
	g.Clear = g.Clear || p.Phase == model.PhCleared && !o.Ground
	for _, x := range t {
		a.logTrap(x)
	}
	a.logTanker(o, now)
}

// logLanding grades a landing: radio and touchdown count for half each.
func (a *App) logLanding(field string, vs, axis float64) {
	g := a.leg
	a.leg = analysis.Leg{}
	if a.lb == nil || a.cfg.Source == "sim" || g.N < 2 {
		return // no exchange with ATC, nothing to grade
	}
	kind, text := analysis.LbVFR, ""
	if g.Ifr {
		kind = analysis.LbIFR
	}
	touch := 10.0
	switch v := math.Abs(vs); {
	case v > 1000:
		touch -= 5
	case v > 700:
		touch -= 2
	}
	switch c := math.Abs(axis); {
	case c > 20:
		touch -= 4
	case c > 10:
		touch -= 2
	}
	score := (g.Radio() + touch) / 2
	text = fmt.Sprintf("Radio %s · toucher %s · %d ft/min · %d m de l'axe", phrase.DecimalComma(g.Radio()), phrase.DecimalComma(touch), int(math.Round(math.Abs(vs)/50)*50), int(math.Abs(axis)))
	if !g.Clear {
		score = math.Min(score-3, analysis.LbPass-1)
		text += " · sans autorisation d'atterrir"
	}
	a.logEntry(kind, field, score, text)
}

func (a *App) logTrap(x carrier.Trap) {
	g := a.leg
	a.leg = analysis.Leg{}
	lso, words := 6.0, "Passe trop peu mesurée"
	switch x.LSO {
	case "O K pass":
		lso, words = 10, "Passe OK"
	case "fair pass":
		lso, words = 7.5, "Passe correcte"
	case "no grade":
		lso, words = 4, "Passe à revoir"
	}
	score := lso
	text := words
	if g.N >= 2 {
		score = lso*0.7 + g.Radio()*0.3
		text += " · Radio " + phrase.DecimalComma(g.Radio())
	}
	if x.Case > 0 {
		text += fmt.Sprintf(" Case %d.", x.Case)
	}
	if x.Night {
		text += " De nuit."
	}
	a.logEntry(analysis.LbBoat, x.Ship, score, text)
}

func (a *App) logTanker(o *traffic.Track, now time.Time) {
	g := &a.leg
	near := func(t *traffic.Track) bool {
		if t.Ground || t.GS < 100 || !model.ReTanker.MatchString(t.Type) {
			return false
		}
		d, c := carrier.Astern(t, o.Pos, t.Trk)
		up := t.AltFt - o.AltFt
		return d > 0 && d < 80 && math.Abs(c) < 45 && up > -10 && up < 90 && math.Abs(t.GS-o.GS) < 10
	}
	if !o.Ground && o.GS > 100 {
		for _, t := range a.e.Tr.Others {
			if !near(t) || g.Tank != "" && g.Tank != t.ID && now.Sub(g.TankAt) < analysis.TankGone {
				continue
			}
			if g.Tank != t.ID {
				g.Tank, g.Held, g.Drift = t.ID, 0, 0
			}
			dt := 0.0
			if x := now.Sub(g.TankAt).Seconds(); x < 5 {
				dt = x
			}
			g.Held += dt
			g.Drift += dt * math.Abs(t.GS-o.GS)
			g.TankAt = now
			return
		}
	}
	if g.Tank == "" || now.Sub(g.TankAt) < analysis.TankGone {
		return
	}
	held, drift, id := g.Held, g.Drift, g.Tank
	g.Tank, g.Held, g.Drift = "", 0, 0
	if held < analysis.TankHold {
		return
	}
	name := "Ravitailleur"
	if t := a.e.Tr.Others[id]; t != nil {
		name = t.Type
	}
	// 7 for one minute, 10 from four upwards; less if the speed wanders.
	score := 7 + math.Min(3, (held-analysis.TankHold)/60) - math.Max(0, drift/held-3)
	a.logEntry(analysis.LbTanker, name, score, fmt.Sprintf("Position tenue %d s · écart de vitesse moyen %s kt", int(held), phrase.DecimalComma(drift/held)))
}
