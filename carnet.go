package main

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// Carnet : ce que le pilote a réussi dans DCS, et les qualifications qui en
// découlent. Il survit à l'effacement des vols, gardés soixante au plus.

const (
	lbVFR    = "vfr"
	lbIFR    = "ifr"
	lbBoat   = "bateau"
	lbTanker = "ravitaillement"

	lbPass = 7.0 // note à partir de laquelle un essai compte
	lbMax  = 3000
	lbDays = 90 // au-delà, la qualification est à entretenir
)

type LogEntry struct {
	At    time.Time `json:"at"`
	Kind  string    `json:"kind"`
	Plane string    `json:"plane"`
	Field string    `json:"field"` // terrain, porte-avions ou ravitailleur
	Score float64   `json:"score"`
	Text  string    `json:"text"`
}

type Logbook struct {
	path string
	l    []LogEntry
}

func loadLogbook(dir string) *Logbook {
	b := &Logbook{path: filepath.Join(dir, "carnet.json")}
	if d, err := os.ReadFile(b.path); err == nil && json.Unmarshal(d, &b.l) != nil {
		b.l = nil
	}
	return b
}

func (b *Logbook) add(x LogEntry) {
	if b.l = append(b.l, x); len(b.l) > lbMax {
		b.l = b.l[len(b.l)-lbMax:]
	}
	b.save()
}

func (b *Logbook) save() {
	d, _ := json.Marshal(b.l)
	if err := replaceFile(b.path, d); err != nil {
		log.Print("carnet : ", err)
	}
}

// qualif dit ce qu'il faut pour valider : n essais réussis, sur places lieux.
type qualif struct {
	Kind, Title, Need string
	N, Places         int
}

var qualifs = []qualif{
	{lbVFR, "VFR", "Cinq arrivées à vue notées 7 ou plus, sur deux aérodromes au moins.", 5, 2},
	{lbIFR, "IFR", "Trois approches aux instruments notées 7 ou plus.", 3, 1},
	{lbBoat, "Porte-avions", "Cinq appontages notés 7 ou plus.", 5, 1},
	{lbTanker, "Ravitaillement", "Trois positions tenues derrière un ravitailleur, notées 7 ou plus.", 3, 1},
}

// QState est l'avancement d'une qualification.
type QState struct {
	Kind   string     `json:"kind"`
	Title  string     `json:"title"`
	Need   string     `json:"need"`
	Done   int        `json:"done"`
	N      int        `json:"n"`
	Places int        `json:"places"` // lieux qui manquent encore
	Got    *time.Time `json:"got,omitempty"`
	Stale  bool       `json:"stale"`
}

func (b *Logbook) state(q qualif, now time.Time) QState {
	s := QState{Kind: q.Kind, Title: q.Title, Need: q.Need, N: q.N}
	where := map[string]bool{}
	var last time.Time
	for _, x := range b.l {
		if x.Kind != q.Kind || x.Score < lbPass {
			continue
		}
		s.Done, last = s.Done+1, x.At
		where[x.Field] = true
		if s.Got == nil && s.Done >= q.N && len(where) >= q.Places {
			at := x.At
			s.Got = &at
		}
	}
	s.Places = max(0, q.Places-len(where))
	s.Stale = s.Got != nil && now.Sub(last) > lbDays*24*time.Hour
	return s
}

func (b *Logbook) view(now time.Time) any {
	q := []QState{}
	for _, x := range qualifs {
		q = append(q, b.state(x, now))
	}
	l := slices.Clone(b.l)
	slices.Reverse(l)
	if len(l) > 200 {
		l = l[:200]
	}
	if l == nil {
		l = []LogEntry{}
	}
	return map[string]any{"quals": q, "last": l, "n": len(b.l)}
}

// ---- Relevé en vol ---------------------------------------------------------

// leg est l'étape en cours, d'un toucher à l'autre.
type leg struct {
	sum, n  int  // messages notés
	ifr     bool // approche aux instruments suivie
	clear   bool // autorisé à atterrir
	bolters int
	tank    string    // ravitailleur suivi
	held    float64   // secondes en position derrière lui
	drift   float64   // somme des écarts de vitesse, en nœuds
	tankAt  time.Time // dernière mesure en position
}

// trap est un appontage, laissé par l'ATC du porte-avions.
type trap struct {
	Ship  string
	LSO   string
	Case  int
	Night bool
}

func (g *leg) radio() float64 { return float64(g.sum) / float64(max(1, g.n)) }

// logEntry range un essai et dit la qualification qu'il fait obtenir.
func (a *App) logEntry(kind, field string, score float64, text string) {
	i := slices.IndexFunc(qualifs, func(q qualif) bool { return q.Kind == kind })
	now := time.Now()
	before := a.lb.state(qualifs[i], now).Got != nil
	score = math.Round(math.Max(0, math.Min(10, score))*10) / 10
	a.lb.add(LogEntry{At: now, Kind: kind, Plane: planeName(a.plane), Field: field, Score: score, Text: text})
	s := a.lb.state(qualifs[i], now)
	a.note("vol", fmt.Sprintf("Carnet · %s · %s sur 10", qualifs[i].Title, french(score)), nil)
	if s.Got != nil && !before {
		a.note("vol", "Qualification obtenue : "+s.Title+".", nil)
		a.add("info", "Qualification obtenue : "+s.Title+".", "")
	}
}

// logTick suit l'étape (verrou tenu). Seuls les vols dans DCS comptent.
func (a *App) logTick(now time.Time) {
	t := a.e.Traps
	a.e.Traps = nil
	if a.lb == nil || a.cfg.Source == "sim" {
		return
	}
	g, o, p := &a.leg, a.e.Tr.Own, a.own()
	if o == nil || p == nil {
		return
	}
	g.ifr = g.ifr || p.IFR.App != "" && !o.Ground
	g.clear = g.clear || p.Phase == phCleared && !o.Ground
	for _, x := range t {
		a.logTrap(x)
	}
	a.logTanker(o, now)
}

// logLanding note un atterrissage : la radio et le toucher pour moitié chacun.
func (a *App) logLanding(field string, vs, axis float64) {
	g := a.leg
	a.leg = leg{}
	if a.lb == nil || a.cfg.Source == "sim" || g.n < 2 {
		return // sans échange avec l'ATC, rien à noter
	}
	kind, text := lbVFR, ""
	if g.ifr {
		kind = lbIFR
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
	score := (g.radio() + touch) / 2
	text = fmt.Sprintf("Radio %s · toucher %s · %d ft/min · %d m de l'axe", french(g.radio()), french(touch), int(math.Round(math.Abs(vs)/50)*50), int(math.Abs(axis)))
	if !g.clear {
		score = math.Min(score-3, lbPass-1)
		text += " · sans autorisation d'atterrir"
	}
	a.logEntry(kind, field, score, text)
}

func (a *App) logTrap(x trap) {
	g := a.leg
	a.leg = leg{}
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
	if g.n >= 2 {
		score = lso*0.7 + g.radio()*0.3
		text += " · Radio " + french(g.radio())
	}
	if x.Case > 0 {
		text += fmt.Sprintf(" Case %d.", x.Case)
	}
	if x.Night {
		text += " De nuit."
	}
	a.logEntry(lbBoat, x.Ship, score, text)
}

// Position tenue derrière un ravitailleur. DCS ne dit pas si le carburant passe :
// Ogma mesure la tenue de position, pas le contact.
const (
	tankHold = 60.0 // secondes pour compter un essai
	tankGone = 45 * time.Second
)

func (a *App) logTanker(o *Track, now time.Time) {
	g := &a.leg
	near := func(t *Track) bool {
		if t.Ground || t.GS < 100 || !reTanker.MatchString(t.Type) {
			return false
		}
		d, c := astern(t, o.Pos, t.Trk)
		up := t.AltFt - o.AltFt
		return d > 0 && d < 80 && math.Abs(c) < 45 && up > -10 && up < 90 && math.Abs(t.GS-o.GS) < 10
	}
	if !o.Ground && o.GS > 100 {
		for _, t := range a.e.Tr.Others {
			if !near(t) || g.tank != "" && g.tank != t.ID && now.Sub(g.tankAt) < tankGone {
				continue
			}
			if g.tank != t.ID {
				g.tank, g.held, g.drift = t.ID, 0, 0
			}
			dt := 0.0
			if x := now.Sub(g.tankAt).Seconds(); x < 5 {
				dt = x
			}
			g.held += dt
			g.drift += dt * math.Abs(t.GS-o.GS)
			g.tankAt = now
			return
		}
	}
	if g.tank == "" || now.Sub(g.tankAt) < tankGone {
		return
	}
	held, drift, id := g.held, g.drift, g.tank
	g.tank, g.held, g.drift = "", 0, 0
	if held < tankHold {
		return
	}
	name := "Ravitailleur"
	if t := a.e.Tr.Others[id]; t != nil {
		name = t.Type
	}
	// 7 pour une minute, 10 à partir de quatre ; moins si la vitesse flotte.
	score := 7 + math.Min(3, (held-tankHold)/60) - math.Max(0, drift/held-3)
	a.logEntry(lbTanker, name, score, fmt.Sprintf("Position tenue %d s · écart de vitesse moyen %s kt", int(held), french(drift/held)))
}
