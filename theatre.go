package main

import (
	"fmt"
	"log"
	"math"
	"strings"
)

// Certaines cartes de DCS se recouvrent : Ramat David est sur Syrie et sur
// Sinaï, avec des fréquences différentes. La position ne suffit donc pas pour
// savoir sur quelle carte on vole. DCS la nomme dans la mission chargée ; à
// défaut, la fréquence appelée départage.

// theatres traduit les noms de DCS (mission.theatre).
var theatres = map[string]string{
	"Caucasus": "Caucase", "Nevada": "Nevada", "Normandy": "Normandie", "TheChannel": "La Manche", "PersianGulf": "Golfe Persique",
	"Syria": "Syrie", "SinaiMap": "Sinaï", "Iraq": "Irak", "Falklands": "Atlantique Sud", "Kola": "Kola", "Afghanistan": "Afghanistan", "GermanyCW": "Allemagne",
}

// Theatre est la carte en cours. Sure : DCS l'a donnée ; sinon elle est déduite.
type Theatre struct {
	Map  string
	Sure bool
}

// À position égale et sans autre indice, la carte Syrie passe devant Sinaï et
// Irak, dont ces terrains ne sont que le bord.
var mapRank = map[string]int{"Syrie": 1, "Normandie": 1}

const sameSpot = 3 * nm

// nearestMap cherche le terrain le plus proche sur la carte t. Sans elle, ou si
// elle est loin de là, toutes les cartes comptent, et stay l'emporte à égalité.
func nearestMap(lat, lon float64, t, stay string) (*Airfield, float64) {
	find := func(m string) (*Airfield, float64) {
		var best *Airfield
		bd := math.Inf(1)
		for _, f := range fields {
			if m != "" && f.Map != m || math.Abs(lat-f.Lat) > 4 {
				continue
			}
			if d := f.Local(lat, lon).Sub(f.Center()).Len(); d < bd {
				best, bd = f, d
			}
		}
		return best, bd
	}
	if t != "" {
		if f, d := find(t); d < 200*nm {
			return f, d
		}
	}
	best, bd := find("")
	if best == nil {
		return batumi, bd
	}
	if best.Map == stay {
		return best, bd
	}
	if f, d := find(stay); stay != "" && f != nil && d < bd+sameSpot {
		return f, d
	}
	for m := range mapRank {
		if f, d := find(m); mapRank[best.Map] == 0 && f != nil && d < bd+sameSpot {
			return f, d
		}
	}
	return best, bd
}

// at donne la position du joueur, ou celle du terrain.
func (e *Engine) at() (lat, lon float64) {
	if o := e.Tr.Own; o != nil {
		return e.F.Geo(o.Pos)
	}
	return e.F.Lat, e.F.Lon
}

func (e *Engine) busy() bool {
	for _, p := range e.Pilots {
		if p.contacted && p.Phase != phLeft && p.Phase != phEnroute && !(p.Phase == phNew && !p.greeted) {
			return true
		}
	}
	return false
}

// elsewhere cherche, au même endroit sur une autre carte, un terrain dont une
// position écoute l'une des fréquences.
func (e *Engine) elsewhere(tuned []float64) *Airfield {
	lat, lon := e.at()
	seen := map[string]bool{e.F.Map: true}
	for _, g := range fields {
		if seen[g.Map] {
			continue
		}
		seen[g.Map] = true
		f, d := nearestMap(lat, lon, g.Map, "")
		if f.Map != g.Map || d > 80*nm {
			continue
		}
		for _, svc := range []string{svcTower, svcGround, svcApproach} {
			for _, x := range f.Freqs(svc) {
				for _, t := range tuned {
					if math.Abs(x-t) < 0.012 {
						return f
					}
				}
			}
		}
	}
	return nil
}

// remap change de carte quand personne n'écoute ici la fréquence appelée et
// qu'elle est celle du même endroit sur une autre carte.
func (e *Engine) remap(tuned []float64) bool {
	if e.Theatre.Sure || len(tuned) == 0 || e.busy() || len(e.listeners(tuned)) > 0 {
		return false
	}
	f := e.elsewhere(tuned)
	if f == nil {
		return false
	}
	log.Printf("carte : %s au lieu de %s, d'après la fréquence %s", f.Map, e.F.Map, mhz(tuned))
	e.Theatre = Theatre{Map: f.Map}
	e.SetField(f)
	return true
}

// remap fait la même chose pour le joueur de ce PC, sauf si le terrain a été
// choisi à la main (verrou tenu).
func (a *App) remap(tuned []float64) {
	if a.cfg.Source == "dcs" && a.cfg.Field == "" && a.e.remap(tuned) {
		a.fieldChanged()
	}
}

// deaf explique pourquoi personne n'entend.
func (e *Engine) deaf(tuned []float64) string {
	return "aucune station sur " + mhz(tuned)
}

// deafHelp ajoute sur quoi Ogma est réglé, et quoi faire (verrou tenu).
func (a *App) deafHelp(tuned []float64) string {
	f := a.e.F
	s := fmt.Sprintf(". Ici %s, carte %s : Sol %s, Tour %s", f.Name, f.Map, f.FreqText(svcGround), f.FreqText(svcTower))
	if g := a.e.elsewhere(tuned); g != nil && a.cfg.Field != "" {
		s += fmt.Sprintf(". C'est la fréquence de %s sur la carte %s : remets le terrain sur Automatique", g.Name, g.Map)
	}
	return s
}

// onTheatre reçoit la carte de la mission chargée, vide si elle est illisible
// (verrou tenu).
func (a *App) onTheatre(name string) {
	name = strings.TrimSpace(name)
	m := theatres[name]
	if m == "" {
		a.e.Theatre.Sure = false
		return
	}
	if t := (Theatre{m, true}); a.e.Theatre != t {
		log.Printf("carte : %s, d'après DCS", m)
		a.e.Theatre = t
	}
	if c, _, ok := strings.Cut(a.cfg.Field, "|"); ok && c != m && a.cfg.Source == "dcs" {
		a.add("info", "Le terrain choisi est sur la carte "+c+", mais tu voles sur "+m+". Ogma repasse en automatique.", "")
		a.cfg.Field, a.cfg.Runway, a.called = "", "", false
		a.save()
	}
}
