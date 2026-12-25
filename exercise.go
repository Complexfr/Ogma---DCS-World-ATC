package main

import (
	"fmt"
	"math"
	"slices"
	"time"
)

// Exercices notés : une situation de départ, des étapes à franchir et une note
// tirée de la phraséologie et des étapes réussies.

type goal struct {
	Label string
	Key   string // "p:" phase atteinte, "i:" demande comprise
}

type exercise struct {
	ID, Title, About string
	Place, Traffic   string // départ au simulateur
	Goals            []goal
	Max              time.Duration
}

var exercises = []exercise{
	{"depart", "Départ à vue", "Mise en route, roulage et décollage.", "parking", "none", []goal{
		{"Mise en route demandée", "i:startup"}, {"Roulage demandé", "i:taxi"}, {"Autorisé au décollage", "p:takeoff"}, {"En l'air", "p:departed"}}, 12 * time.Minute},
	{"circuit", "Tour de piste", "Vent arrière, finale et atterrissage.", "downwind", "none", []goal{
		{"Intégré au circuit", "p:pattern"}, {"Finale annoncée", "i:final"}, {"Autorisé à atterrir", "p:cleared"}, {"Posé", "p:rollout"}}, 12 * time.Minute},
	{"arrivee", "Arrivée avec trafic", "Rejoindre un terrain où d'autres avions tournent.", "inbound", "busy", []goal{
		{"Arrivée annoncée", "i:inbound"}, {"Intégré au circuit", "p:pattern"}, {"Autorisé à atterrir", "p:cleared"}, {"Posé", "p:rollout"}}, 18 * time.Minute},
	{"ifr", "Approche aux instruments", "Demander une approche et la suivre jusqu'au sol.", "far", "none", []goal{
		{"Approche demandée", "i:ifr"}, {"Approche en cours", "x:approach"}, {"Autorisé à atterrir", "p:cleared"}, {"Posé", "p:rollout"}}, 20 * time.Minute},
	{"clairance", "Clairance IFR", "Demander la clairance et répéter le code.", "parking", "none", []goal{
		{"Clairance demandée", "i:ifr"}, {"Code répété", "x:squawk"}, {"Mise en route demandée", "i:startup"}}, 8 * time.Minute},
	{"awacs", "Travail avec l'AWACS", "Check-in, situation, menace la plus proche, retour.", "far", "bandits", []goal{
		{"Check-in", "i:checkin"}, {"Situation demandée", "i:picture"}, {"Menace demandée", "i:dope"}, {"Retour annoncé", "i:rtb"}}, 10 * time.Minute},
	{"jtac", "Appui au sol", "Neuf lignes, passe et bilan avec Warrior.", "far", "targets", []goal{
		{"Check-in", "i:checkin"}, {"Neuf lignes reçues", "i:nine"}, {"Passe annoncée", "i:hot"}, {"Fin de passe", "i:off"}}, 12 * time.Minute},
	{"urgence", "Urgence en vol", "Déclarer une détresse et se poser.", "far", "none", []goal{
		{"Détresse déclarée", "i:mayday"}, {"Autorisé à atterrir", "p:cleared"}, {"Posé", "p:rollout"}}, 18 * time.Minute},
	{"bateau", "Appontage", "De l'appel à Marshal jusqu'au pont.", "boat", "none", []goal{
		{"Appel à Marshal", "i:inbound"}, {"Entrée dans le circuit", "x:charlie"}, {"Balle annoncée", "i:ball"}, {"Sur le pont", "x:deck"}}, 25 * time.Minute},
}

// Run est l'exercice en cours.
type Run struct {
	ex     *exercise
	done   map[string]bool
	start  time.Time
	n, sum int
	Result string
	Score  int
	over   bool
}

func (a *App) startExercise(id string) error {
	i := slices.IndexFunc(exercises, func(x exercise) bool { return x.ID == id })
	if i < 0 {
		a.run = nil
		return nil
	}
	x := &exercises[i]
	if a.cfg.Source == "sim" {
		a.reset()
		if a.sim.F != a.e.F {
			a.sim.Move(a.e.F)
		}
		a.sim.Scenario("none")
		a.sim.Place(x.Place)
		a.sim.Scenario(x.Traffic)
	}
	a.e.Did = map[string]bool{}
	a.run = &Run{ex: x, done: map[string]bool{}, start: time.Now()}
	return nil
}

// did retient une demande comprise, pour les exercices.
func (e *Engine) did(in string) {
	if e.Did != nil {
		e.Did["i:"+in] = true
	}
}

// watchExercise coche les étapes franchies et note à la fin (verrou tenu).
func (a *App) watchExercise(now time.Time) {
	r := a.run
	if r == nil || r.over {
		return
	}
	d, p := a.e.Did, a.own()
	if d == nil {
		return
	}
	d["p:"+p.Phase] = true
	if p.IFR.App != "" {
		d["x:approach"] = true
	}
	if p.IFR.On && p.Code != "" && p.lastKind != "clearance" {
		d["x:squawk"] = true
	}
	switch a.e.CV.Phase {
	case cvCharlie, cvBall:
		d["x:charlie"] = true
	case cvDeck:
		d["x:deck"] = true
	}
	left := 0
	for _, g := range r.ex.Goals {
		if r.done[g.Key] = r.done[g.Key] || d[g.Key]; !r.done[g.Key] {
			left++
		}
	}
	if left == 0 || now.Sub(r.start) > r.ex.Max {
		a.endExercise(now, left)
	}
}

func (a *App) endExercise(now time.Time, left int) {
	r := a.run
	r.over = true
	talk := 0.0
	if r.n > 0 {
		talk = float64(r.sum) / float64(r.n)
	}
	n := len(r.ex.Goals)
	// Moitié pour les étapes, moitié pour la phraséologie.
	r.Score = int(math.Round(5*float64(n-left)/float64(n) + talk/2))
	r.Result = fmt.Sprintf("Note %d sur 10. Étapes : %d sur %d. Phraséologie : %s sur 10, %d messages.", r.Score, n-left, n, french(talk), r.n)
	if left > 0 {
		r.Result += " Temps écoulé."
	}
	a.note("vol", "Exercice « "+r.ex.Title+" » : "+r.Result, nil)
	a.saveFlight()
}

func french(v float64) string {
	b := []byte(fmt.Sprintf("%.1f", v))
	if i := slices.Index(b, '.'); i >= 0 {
		b[i] = ','
	}
	return string(b)
}

func (a *App) exerciseView() map[string]any {
	l := []map[string]string{}
	for _, x := range exercises {
		l = append(l, map[string]string{"id": x.ID, "title": x.Title, "about": x.About})
	}
	v := map[string]any{"list": l}
	if r := a.run; r != nil {
		g := []map[string]any{}
		for _, x := range r.ex.Goals {
			g = append(g, map[string]any{"label": x.Label, "ok": r.done[x.Key]})
		}
		v["run"] = map[string]any{"title": r.ex.Title, "goals": g, "result": r.Result}
	}
	return v
}
