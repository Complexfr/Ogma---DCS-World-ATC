package main

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// NoFly est une zone interdite tracée par le joueur : DCS ne donne pas celles de
// la mission.
type NoFly struct {
	Map    string  `json:"map"`
	Name   string  `json:"name"`
	Lat    float64 `json:"lat"`
	Lon    float64 `json:"lon"`
	Radius float64 `json:"radius"` // NM
	Top    int     `json:"top"`    // pieds, 0 : sans plafond
	Range  bool    `json:"range"`  // champ de tir, pas zone interdite
}

func (e *Engine) inZone(z NoFly, pos Vec, alt float64) bool {
	return z.Map == e.F.Map && (z.Top == 0 || alt < float64(z.Top)) && pos.Sub(e.F.Local(z.Lat, z.Lon)).Len() < z.Radius*nm
}

// zoneWatch prévient avant l'entrée, ordonne la sortie, puis annonce
// l'interception sur la fréquence de détresse.
func (e *Engine) zoneWatch(o *Track, quiet bool) {
	if o == nil || o.Ground || o.GS < 60 {
		return
	}
	g := e.sidePilot(svcGuard)
	g.Svc, g.greeted = svcGuard, true
	p := e.Pilots["own"]
	// En contact avec un contrôleur : il s'en charge. Sinon, la fréquence de détresse.
	by := g
	if p != nil && p.contacted && p.Phase != phLeft && p.Svc != svcGround {
		by = p
	}
	who := g.Callsign
	if p != nil {
		who = p.Callsign
	}
	g.Callsign = who
	if !quiet || e.Now().Sub(g.lastAt) < 5*time.Second {
		return
	}
	inside := false
	for i, z := range e.NoFly {
		if z.Map != e.F.Map || z.Range {
			continue
		}
		c := e.F.Local(z.Lat, z.Lon)
		key := fmt.Sprintf("zone%d", i)
		if e.inZone(z, o.Pos, o.AltFt) {
			inside = true
			out := norm360(o.Pos.Sub(c).Hdg())
			if o.Pos.Sub(c).Len() < 500 {
				out = o.Trk
			}
			switch {
			case e.zoneIn.IsZero():
				e.zoneIn = e.Now()
				g.told[key] = e.Now()
				e.say(by, "", "", "you have entered restricted area %s, leave immediately heading %s", z.Name, e.mag(out))
			case e.Now().Sub(e.zoneIn) > 45*time.Second && e.once(g, key+"2", 5*time.Minute):
				e.say(g, "", "", "this is guard, you are inside restricted area %s, turn immediately heading %s or you will be intercepted", z.Name, e.mag(out))
			case e.Now().Sub(e.zoneIn) > 45*time.Second:
				if t := e.interceptor(o); t != nil && e.once(g, "intercept", 3*time.Minute) {
					e.say(g, "", "", "you have been intercepted by %s, rock your wings to acknowledge and follow, heading %s", spokenType(t.Type), e.mag(out))
				}
			}
			continue
		}
		if z.Top != 0 && o.AltFt+o.VS*2 > float64(z.Top) {
			continue
		}
		// Entrée prévue dans les deux minutes.
		v := dirVec(o.Trk).Mul(o.GS * kt)
		rel := c.Sub(o.Pos)
		tm := clamp(rel.Dot(v)/math.Max(1, v.Dot(v)), 0, 120)
		if rel.Sub(v.Mul(tm)).Len() < z.Radius*nm && e.once(g, key, 3*time.Minute) {
			brg, half := rel.Hdg(), math.Asin(math.Min(1, (z.Radius+2)*nm/math.Max(rel.Len(), 1)))/rad
			turn := norm360(brg + half)
			if math.Abs(angDiff(norm360(brg-half), o.Trk)) < math.Abs(angDiff(turn, o.Trk)) {
				turn = norm360(brg - half)
			}
			e.say(by, "", "", "restricted area %s ahead, %s, %s", z.Name, miles(rel.Len()-z.Radius*nm), e.turn(o, turn))
		}
	}
	if !inside {
		if !e.zoneIn.IsZero() && e.Now().Sub(e.zoneIn) > 45*time.Second {
			e.say(by, "", "", "you are clear of the restricted area, resume own navigation")
		}
		e.zoneIn = time.Time{}
	}
}

// interceptor : un avion venu voler à côté de toi.
func (e *Engine) interceptor(o *Track) *Track {
	for _, t := range e.Tr.List() {
		if !t.Ground && t.Pos.Sub(o.Pos).Len() < 1500 && math.Abs(t.AltFt-o.AltFt) < 1500 && math.Abs(angDiff(t.Trk, o.Trk)) < 30 && t.GS > 60 {
			return t
		}
	}
	return nil
}

// zoneCmd ajoute "x,y,rayon,plafond,nom" (NM depuis le terrain) ou retire "-n"
// (verrou tenu).
func (a *App) zoneCmd(arg string) error {
	if n, err := strconv.Atoi(strings.TrimPrefix(arg, "-")); err == nil && strings.HasPrefix(arg, "-") {
		if n < 0 || n >= len(a.cfg.Zones) {
			return errors.New("zone inconnue")
		}
		a.cfg.Zones = append(append([]NoFly{}, a.cfg.Zones[:n]...), a.cfg.Zones[n+1:]...)
	} else {
		arg, isRange := strings.CutPrefix(arg, "tir,")
		w := strings.SplitN(arg, ",", 5)
		if len(w) != 5 || len(a.cfg.Zones) >= 40 {
			return errors.New("zone refusée")
		}
		var v [4]float64
		for i := range v {
			x, err := strconv.ParseFloat(strings.TrimSpace(w[i]), 64)
			if err != nil || math.IsNaN(x) || math.Abs(x) > 100000 {
				return errors.New("valeur de zone incorrecte")
			}
			v[i] = x
		}
		if v[2] < 0.5 || v[2] > 100 || v[3] < 0 {
			return errors.New("rayon entre 0,5 et 100 milles")
		}
		name := strings.TrimSpace(w[4])
		if name == "" {
			name = strings.Fields("Alpha Bravo Charlie Delta Echo Foxtrot Golf Hotel India Juliett")[len(a.cfg.Zones)%10]
		}
		lat, lon := a.e.F.Geo(Vec{v[0] * nm, v[1] * nm})
		a.cfg.Zones = append(a.cfg.Zones, NoFly{a.e.F.Map, name[:min(len(name), 24)], lat, lon, v[2], int(v[3]), isRange})
	}
	a.apply()
	a.save()
	return nil
}

func (a *App) zoneView() []map[string]any {
	l := []map[string]any{}
	for i, z := range a.cfg.Zones {
		if z.Map == a.e.F.Map {
			p := a.e.F.Local(z.Lat, z.Lon)
			l = append(l, map[string]any{"i": i, "name": z.Name, "x": p.X / nm, "y": p.Y / nm, "r": z.Radius, "top": z.Top, "range": z.Range})
		}
	}
	return l
}
