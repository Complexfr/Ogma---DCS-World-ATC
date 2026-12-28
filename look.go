package main

import (
	"math"
	"strings"
	"time"
)

// Aérodrome dont on consulte les fréquences, dans la fenêtre d'Ogma et dans
// celle de DCS. L'ATC, lui, suit toujours l'avion.

const (
	lookDep  = "@depart"
	lookNear = "@proche"
)

type lookState struct {
	dep, near *Airfield
	at        time.Time
}

// lookTick retient le terrain de départ, le dernier où l'avion était au sol, et
// le plus proche (verrou tenu).
func (a *App) lookTick(now time.Time) {
	s, o := &a.look, a.e.Tr.Own
	if o == nil || now.Sub(s.at) < time.Second {
		return
	}
	s.at = now
	lat, lon := a.e.F.Geo(o.Pos)
	f, d := nearestMap(lat, lon, a.e.Theatre.Map, a.e.F.Map)
	if f == nil || math.IsInf(d, 1) {
		return
	}
	s.near = f
	if s.dep != nil && s.dep.Map != f.Map { // autre mission
		s.dep = nil
	}
	if o.Ground && d < 5000 {
		s.dep = f
	}
}

// depField est le terrain de départ : celui que l'avion a quitté, sinon celui
// du plan de vol déposé.
func (a *App) depField() *Airfield {
	if a.look.dep != nil {
		return a.look.dep
	}
	if f := a.e.filedPlan(); f != nil {
		return fieldNamed(f.Plan.Map, f.Plan.Dep)
	}
	return nil
}

// lookF est le terrain consulté (verrou tenu).
func (a *App) lookF() *Airfield {
	f := a.e.F.main()
	var x *Airfield
	switch a.cfg.Look {
	case "":
	case lookDep:
		x = a.depField()
	case lookNear:
		x = a.look.near
	default:
		m, n, _ := strings.Cut(a.cfg.Look, "|")
		x = fieldNamed(m, n)
	}
	if x != nil {
		f = x.main()
	}
	return f
}

// lookView donne à l'interface le terrain consulté et ceux des choix automatiques.
func (a *App) lookView() map[string]string {
	name := func(f *Airfield) string {
		if f == nil {
			return ""
		}
		return f.Name
	}
	id := ""
	if f := a.lookF(); f != a.e.F.main() {
		id = f.Map + "|" + f.Name
	}
	return map[string]string{"id": id, "sel": a.cfg.Look, "dep": name(a.depField()), "near": name(a.look.near)}
}

// lookName est l'en-tête des fréquences dans la fenêtre de DCS.
func (a *App) lookName() string {
	n := a.lookF().Name
	switch {
	case a.cfg.Look == lookDep && a.depField() != nil:
		return a.subTr("Départ") + " · " + n
	case a.cfg.Look == lookNear && a.look.near != nil:
		return a.subTr("Le plus proche") + " · " + n
	}
	return n
}
