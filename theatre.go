package main

import (
	"fmt"
	"log"
	"math"
	"strings"
)

// Some DCS maps overlap: Ramat David is on both Syria and Sinai, with different
// frequencies. The position is therefore not enough to know which map we are
// flying on. DCS names it in the loaded mission; failing that, the frequency
// called decides.

// theatres translates the DCS names (mission.theatre).
var theatres = map[string]string{
	"Caucasus": "Caucase", "Nevada": "Nevada", "Normandy": "Normandie", "TheChannel": "La Manche", "PersianGulf": "Golfe Persique",
	"Syria": "Syrie", "SinaiMap": "Sinaï", "Iraq": "Irak", "Falklands": "Atlantique Sud", "Kola": "Kola", "Afghanistan": "Afghanistan", "GermanyCW": "Allemagne",
}

// Theatre is the current map. Sure: DCS gave it; otherwise it is inferred.
type Theatre struct {
	Map  string
	Sure bool
}

// With equal positions and no other clue, the Syria map comes before Sinai and
// Iraq, where these airfields are only on the edge.
var mapRank = map[string]int{"Syrie": 1, "Normandie": 1}

const sameSpot = 3 * nm

// nearestMap finds the nearest airfield on map t. Without it, or if it is far from
// there, all maps count, and stay wins ties.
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

// at gives the position of the player, or that of the airfield.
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

// elsewhere looks, at the same spot on another map, for an airfield with a
// position listening on one of the frequencies.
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

// remap changes map when nobody here is listening on the frequency called and it
// belongs to the same spot on another map.
func (e *Engine) remap(tuned []float64) bool {
	if e.Theatre.Sure || len(tuned) == 0 || e.busy() || len(e.listeners(tuned)) > 0 {
		return false
	}
	f := e.elsewhere(tuned)
	if f == nil {
		return false
	}
	log.Printf("map: %s instead of %s, from frequency %s", f.Map, e.F.Map, mhz(tuned))
	e.Theatre = Theatre{Map: f.Map}
	e.SetField(f)
	return true
}

// remap does the same for the player on this PC, unless the airfield was chosen by
// hand (lock held).
func (a *App) remap(tuned []float64) {
	if a.cfg.Source == "dcs" && a.cfg.Field == "" && a.e.remap(tuned) {
		a.fieldChanged()
	}
}

// deaf explains why nobody hears.
func (e *Engine) deaf(tuned []float64) string {
	return "aucune station sur " + mhz(tuned)
}

// deafHelp adds what Ogma is set to, and what to do (lock held).
func (a *App) deafHelp(tuned []float64) string {
	f := a.e.F
	s := fmt.Sprintf(". Ici %s, carte %s : Sol %s, Tour %s", f.Name, f.Map, f.FreqText(svcGround), f.FreqText(svcTower))
	if g := a.e.elsewhere(tuned); g != nil && a.cfg.Field != "" {
		s += fmt.Sprintf(". C'est la fréquence de %s sur la carte %s : remets le terrain sur Automatique", g.Name, g.Map)
	}
	return s
}

// onTheatre receives the map of the loaded mission, empty if it is unreadable
// (lock held).
func (a *App) onTheatre(name string) {
	name = strings.TrimSpace(name)
	m := theatres[name]
	if m == "" {
		a.e.Theatre.Sure = false
		return
	}
	if t := (Theatre{m, true}); a.e.Theatre != t {
		log.Printf("map: %s, from DCS", m)
		a.e.Theatre = t
	}
	if c, _, ok := strings.Cut(a.cfg.Field, "|"); ok && c != m && a.cfg.Source == "dcs" {
		a.add("info", "Le terrain choisi est sur la carte "+c+", mais tu voles sur "+m+". Ogma repasse en automatique.", "")
		a.cfg.Field, a.cfg.Runway, a.called = "", "", false
		a.save()
	}
}
