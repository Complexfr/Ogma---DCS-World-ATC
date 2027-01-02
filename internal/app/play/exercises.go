package play

import (
	"fmt"
	"math"
	"slices"
	"time"

	"ogma/internal/app/core"
	"ogma/internal/app/logs"
	"ogma/internal/config"
	"ogma/internal/domain/atc/carrier"
	"ogma/internal/domain/phrase"
)

// Exercises runs the scored exercises.
type Exercises struct {
	*core.Base
	Session  *logs.Session
	Settings *Settings

	Run *Run // scored exercise
}

// Graded exercises: a starting situation, steps to complete and a grade based on
// phraseology and completed steps.

type goal struct {
	Label string
	Key   string // "p:" phase reached, "i:" request understood
}

type exercise struct {
	ID, Title, About string
	Place, Traffic   string // start in the simulator
	Goals            []goal
	Max              time.Duration
}

var ExerciseList = []exercise{
	{"depart", "Départ à vue", "Mise en route, roulage et décollage.", "parking", "none", []goal{
		{"Mise en route demandée", "i:startup"}, {"Roulage demandé", "i:taxi"}, {"Autorisé au décollage", "p:takeoff"}, {"En l'air", "p:departed"}}, config.Exercises.Departure},
	{"circuit", "Tour de piste", "Vent arrière, finale et atterrissage.", "downwind", "none", []goal{
		{"Intégré au circuit", "p:pattern"}, {"Finale annoncée", "i:final"}, {"Autorisé à atterrir", "p:cleared"}, {"Posé", "p:rollout"}}, config.Exercises.Circuit},
	{"arrivee", "Arrivée avec trafic", "Rejoindre un terrain où d'autres avions tournent.", "inbound", "busy", []goal{
		{"Arrivée annoncée", "i:inbound"}, {"Intégré au circuit", "p:pattern"}, {"Autorisé à atterrir", "p:cleared"}, {"Posé", "p:rollout"}}, config.Exercises.Arrival},
	{"ifr", "Approche aux instruments", "Demander une approche et la suivre jusqu'au sol.", "far", "none", []goal{
		{"Approche demandée", "i:ifr"}, {"Approche en cours", "x:approach"}, {"Autorisé à atterrir", "p:cleared"}, {"Posé", "p:rollout"}}, config.Exercises.Approach},
	{"clairance", "Clairance IFR", "Demander la clairance et répéter le code.", "parking", "none", []goal{
		{"Clairance demandée", "i:ifr"}, {"Code répété", "x:squawk"}, {"Mise en route demandée", "i:startup"}}, config.Exercises.Clearance},
	{"awacs", "Travail avec l'AWACS", "Check-in, situation, menace la plus proche, retour.", "far", "bandits", []goal{
		{"Check-in", "i:checkin"}, {"Situation demandée", "i:picture"}, {"Menace demandée", "i:dope"}, {"Retour annoncé", "i:rtb"}}, config.Exercises.Awacs},
	{"jtac", "Appui au sol", "Neuf lignes, passe et bilan avec Warrior.", "far", "targets", []goal{
		{"Check-in", "i:checkin"}, {"Neuf lignes reçues", "i:nine"}, {"Passe annoncée", "i:hot"}, {"Fin de passe", "i:off"}}, config.Exercises.Strike},
	{"urgence", "Urgence en vol", "Déclarer une détresse et se poser.", "far", "none", []goal{
		{"Détresse déclarée", "i:mayday"}, {"Autorisé à atterrir", "p:cleared"}, {"Posé", "p:rollout"}}, config.Exercises.Emergency},
	{"bateau", "Appontage", "De l'appel à Marshal jusqu'au pont.", "boat", "none", []goal{
		{"Appel à Marshal", "i:inbound"}, {"Entrée dans le circuit", "x:charlie"}, {"Balle annoncée", "i:ball"}, {"Sur le pont", "x:deck"}}, config.Exercises.Carrier},
}

// Run is the current exercise.
type Run struct {
	Ex     *exercise
	Done   map[string]bool
	Start  time.Time
	N, Sum int
	Result string
	Score  int
	Over   bool
}

func (a *Exercises) StartExercise(id string) error {
	i := slices.IndexFunc(ExerciseList, func(x exercise) bool { return x.ID == id })
	if i < 0 {
		a.Run = nil
		return nil
	}
	x := &ExerciseList[i]
	if a.Cfg.Source == "sim" {
		a.Settings.Reset()
		if a.Sim.F != a.E.F {
			a.Sim.Move(a.E.F)
		}
		a.Sim.Scenario("none")
		a.Sim.Place(x.Place)
		a.Sim.Scenario(x.Traffic)
	}
	a.E.Did = map[string]bool{}
	a.Run = &Run{Ex: x, Done: map[string]bool{}, Start: time.Now()}
	return nil
}

// WatchExercise ticks the completed steps and grades at the end (lock held).
func (a *Exercises) WatchExercise(now time.Time) {
	r := a.Run
	if r == nil || r.Over {
		return
	}
	d, p := a.E.Did, a.Own()
	if d == nil {
		return
	}
	d["p:"+p.Phase] = true
	if p.IFR.App != "" {
		d["x:approach"] = true
	}
	if p.IFR.On && p.Code != "" && p.LastKind != "clearance" {
		d["x:squawk"] = true
	}
	switch a.E.CV.Phase {
	case carrier.CvCharlie, carrier.CvBall:
		d["x:charlie"] = true
	case carrier.CvDeck:
		d["x:deck"] = true
	}
	left := 0
	for _, g := range r.Ex.Goals {
		if r.Done[g.Key] = r.Done[g.Key] || d[g.Key]; !r.Done[g.Key] {
			left++
		}
	}
	if left == 0 || now.Sub(r.Start) > r.Ex.Max {
		a.endExercise(now, left)
	}
}

func (a *Exercises) endExercise(now time.Time, left int) {
	r := a.Run
	r.Over = true
	talk := 0.0
	if r.N > 0 {
		talk = float64(r.Sum) / float64(r.N)
	}
	n := len(r.Ex.Goals)
	// Half for the steps, half for phraseology.
	r.Score = int(math.Round(5*float64(n-left)/float64(n) + talk/2))
	r.Result = fmt.Sprintf("Note %d sur 10. Étapes : %d sur %d. Phraséologie : %s sur 10, %d messages.", r.Score, n-left, n, phrase.DecimalComma(talk), r.N)
	if left > 0 {
		r.Result += " Temps écoulé."
	}
	a.Session.Note("vol", "Exercice « "+r.Ex.Title+" » : "+r.Result, nil)
	a.Session.SaveFlight()
}

// ExerciseInfo is what the window shows of the exercises.
type ExerciseInfo struct {
	List []ExerciseLine `json:"list"`
	Run  *RunInfo       `json:"run,omitempty"`
}

// ExerciseLine is an exercise that can be started.
type ExerciseLine struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	About string `json:"about"`
}

// RunInfo is the exercise being flown.
type RunInfo struct {
	Title  string     `json:"title"`
	Goals  []GoalInfo `json:"goals"`
	Result string     `json:"result"`
}

// GoalInfo is a goal, reached or not.
type GoalInfo struct {
	Label string `json:"label"`
	OK    bool   `json:"ok"`
}

func (a *Exercises) ExerciseView() ExerciseInfo {
	l := []ExerciseLine{}
	for _, x := range ExerciseList {
		l = append(l, ExerciseLine{x.ID, x.Title, x.About})
	}
	v := ExerciseInfo{List: l}
	if r := a.Run; r != nil {
		g := []GoalInfo{}
		for _, x := range r.Ex.Goals {
			g = append(g, GoalInfo{x.Label, r.Done[x.Key]})
		}
		v.Run = &RunInfo{r.Ex.Title, g, r.Result}
	}
	return v
}
