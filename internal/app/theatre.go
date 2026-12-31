package app

import (
	"fmt"
	"log"
	"strings"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
)

// remap does the same for the player on this PC, unless the airfield was chosen by
// hand (lock held).
func (a *App) remap(tuned []float64) {
	if a.cfg.Source == "dcs" && a.cfg.Field == "" && a.e.Remap(tuned) {
		a.fieldChanged()
	}
}

// deafHelp adds what Ogma is set to, and what to do (lock held).
func (a *App) deafHelp(tuned []float64) string {
	f := a.e.F
	s := fmt.Sprintf(". Ici %s, carte %s : Sol %s, Tour %s", f.Name, f.Map, f.FreqText(station.Ground), f.FreqText(station.Tower))
	if g := a.e.Elsewhere(tuned); g != nil && a.cfg.Field != "" {
		s += fmt.Sprintf(". C'est la fréquence de %s sur la carte %s : remets le terrain sur Automatique", g.Name, g.Map)
	}
	return s
}

// onTheatre receives the map of the loaded mission, empty if it is unreadable
// (lock held).
func (a *App) onTheatre(name string) {
	name = strings.TrimSpace(name)
	m := geo.Theatres[name]
	if m == "" {
		a.e.Theatre.Sure = false
		return
	}
	if t := (geo.Theatre{Map: m, Sure: true}); a.e.Theatre != t {
		log.Printf("map: %s, from DCS", m)
		a.e.Theatre = t
	}
	if c, _, ok := strings.Cut(a.cfg.Field, "|"); ok && c != m && a.cfg.Source == "dcs" {
		a.add("info", "Le terrain choisi est sur la carte "+c+", mais tu voles sur "+m+". Ogma repasse en automatique.", "")
		a.cfg.Field, a.cfg.Runway, a.called = "", "", false
		a.save()
	}
}
