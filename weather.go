package main

import (
	"fmt"
	"log"
	"math"
	"strings"
	"time"
)

// Météo de la mission, lue par OgmaHook.lua. DCS ne donne pas les nuages ni la
// visibilité à l'export : ils viennent du fichier de la mission chargée.
// Rien de tout cela n'existe avec la météo dynamique, sauf la température.

type Weather struct {
	At     time.Time // zéro : météo inconnue
	Sky    string    // "", "few", "scattered", "broken", "overcast"
	SkyOK  bool      // nuages connus, même s'il n'y en a pas
	BaseM  float64   // base des nuages, mètres au-dessus de la mer
	Precip int       // 0 rien, 1 pluie, 2 orage, 3 neige, 4 tempête de neige
	VisM   float64   // visibilité sans le brouillard, 0 si inconnue
	FogM   float64   // visibilité dans le brouillard, 0 s'il n'y en a pas
	FogTop float64   // sommet du brouillard, mètres au-dessus de la mer
	Dust   bool
	Temp   *float64 // au niveau de la mer
}

// weatherOf traduit le message du script : unités et codes de DCS.
func weatherOf(m exportMsg, now time.Time) Weather {
	w := Weather{At: now, Temp: m.T}
	if m.Dyn {
		return w
	}
	w.VisM, w.BaseM, w.Precip = m.Vis, m.Base, m.Prec
	w.SkyOK = m.Dens != nil || m.Preset != ""
	n := -1
	fmt.Sscanf(strings.TrimLeft(m.Preset, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"), "%d", &n)
	switch p := m.Preset; {
	case strings.Contains(strings.ToUpper(p), "RAIN"):
		w.Precip = 1
		if m.T != nil && *m.T <= 5 {
			w.Precip = 3
		}
		w.Sky = "overcast"
		if n > 3 {
			w.Sky = "broken" // pluies légères
		} else { // DCS annonce 3 à 5 km, 1 à 5 km pour la deuxième
			v := 4000.0
			if n == 2 {
				v = 3000
			}
			w.VisM = minKnown(w.VisM, v)
		}
	case p != "" && n >= 0: // nom donné par DCS : Light Scattered, Scattered, Broken, Overcast
		switch {
		case n >= 21:
			w.Sky = "overcast"
		case n >= 13:
			w.Sky = "broken"
		case n >= 3:
			w.Sky = "scattered"
		default:
			w.Sky = "few"
		}
	case p != "":
		w.Sky = "broken"
	case m.Dens != nil:
		switch d := *m.Dens; {
		case d >= 9:
			w.Sky = "overcast"
		case d >= 6:
			w.Sky = "broken"
		case d >= 4:
			w.Sky = "scattered"
		case d >= 1:
			w.Sky = "few"
		}
	}
	if m.Fog > 0 {
		w.FogM, w.FogTop = m.Fog, m.FogTop
	}
	if m.Dust > 0 {
		w.Dust, w.VisM = true, minKnown(w.VisM, m.Dust)
	}
	return w
}

func minKnown(a, b float64) float64 {
	if a <= 0 {
		return b
	}
	return min(a, b)
}

const ftM = 0.3048

// visibility au terrain, en mètres ; 0 si inconnue.
func (e *Engine) visibility() float64 {
	if w := &e.Wx; w.FogM > 0 && w.FogTop > e.F.ElevFt*ftM {
		return minKnown(w.VisM, w.FogM)
	}
	return e.Wx.VisM
}

// skyFt est la hauteur de la couche au-dessus du terrain, en pieds.
func (e *Engine) skyFt() int {
	h := e.Wx.BaseM/ftM - e.F.ElevFt
	if h < 10000 {
		return max(round(h, 100), 100)
	}
	return round(h, 1000)
}

// ceiling : hauteur de la première couche qui couvre plus de la moitié du ciel.
func (e *Engine) ceiling() (ft int, ok bool) {
	if e.Wx.Sky != "broken" && e.Wx.Sky != "overcast" {
		return 0, false
	}
	return e.skyFt(), true
}

// below dit si le temps est sous une visibilité ou un plafond.
func (e *Engine) below(vis float64, ceil int) bool {
	v := e.visibility()
	c, ok := e.ceiling()
	return v > 0 && v < vis || ok && c < ceil
}

// imc : conditions sous les minimums du vol à vue dans une zone de contrôle
// (5 km de visibilité, plafond de 1500 pieds).
func (e *Engine) imc() bool { return e.below(5000, 1500) }

func (e *Engine) visText() string {
	v := e.visibility()
	switch {
	case v <= 0:
		return ""
	case e.InHg: // usage américain : milles terrestres
		if n := v / 1609.34; n >= 10 {
			return "visibility 10 miles or more"
		} else if n >= 1.5 {
			return fmt.Sprintf("visibility %d miles", int(math.Round(n)))
		} else if n >= 0.75 {
			return "visibility 1 mile"
		}
		return "visibility less than 1 mile"
	case v >= 9999:
		return "visibility 10 kilometers or more"
	case v >= 5000:
		return fmt.Sprintf("visibility %d kilometers", int(v/1000))
	}
	return fmt.Sprintf("visibility %d meters", max(int(v/100)*100, 50))
}

func (e *Engine) skyText() string {
	w := &e.Wx
	switch {
	case !w.SkyOK:
		return ""
	case w.Sky == "":
		return "sky clear"
	case w.Sky == "overcast":
		return fmt.Sprintf("overcast %d feet", e.skyFt())
	}
	return fmt.Sprintf("%s clouds %d feet", w.Sky, e.skyFt())
}

// wxText : visibilité, temps présent, nuages, température. Vide si inconnu.
func (e *Engine) wxText() string {
	w := &e.Wx
	l := []string{e.visText()}
	if v := e.visibility(); w.FogM > 0 && w.FogTop > e.F.ElevFt*ftM && v < 5000 {
		l = append(l, map[bool]string{true: "fog", false: "mist"}[v < 1000])
	} else if w.Dust {
		l = append(l, "dust")
	}
	l = append(l, []string{"", "rain", "thunderstorm", "snow", "snowstorm"}[min(max(w.Precip, 0), 4)], e.skyText())
	if w.Temp != nil {
		t := int(math.Round(*w.Temp - 0.0065*e.F.ElevFt*ftM))
		if t < 0 {
			l = append(l, fmt.Sprintf("temperature minus %d", -t))
		} else {
			l = append(l, fmt.Sprintf("temperature %d", t))
		}
	}
	s := ""
	for _, x := range l {
		if x != "" {
			s += x + ", "
		}
	}
	return s
}

// expected est l'approche annoncée par l'ATIS, vide si le temps est inconnu.
func (e *Engine) expected(arr string) string {
	switch {
	case !e.Wx.SkyOK:
		return ""
	case !e.imc():
		return "expect visual approach"
	case e.F.ILS(arr) != "":
		return "expect I L S approach"
	case e.F.CanVector(arr):
		return "expect radar approach"
	}
	return ""
}

// vfrNotice prévient une fois un pilote à vue que le temps ne le permet pas.
// En dessous de 1500 m ou 600 pieds, même le VFR spécial n'est pas conseillé.
func (e *Engine) vfrNotice(p *Pilot, arriving bool) {
	if p.svfr || p.IFR.On || !e.imc() {
		return
	}
	p.svfr = true
	s := "field below V F R minima, "
	if v := e.visText(); v != "" {
		s += v + ", "
	}
	if _, ok := e.ceiling(); ok {
		s += e.skyText() + ", "
	}
	switch {
	case !e.below(1500, 600):
		s += "special V F R approved, remain clear of cloud, "
	case arriving:
		s += "recommend instrument approach, "
	default:
		s += "recommend I F R departure, "
	}
	p.pre += s
}

// boatCase choisit la procédure d'appontage : 3000 pieds et 5 nautiques pour la
// Case I, 1000 pieds pour la Case II, sinon Case III, comme de nuit.
func (e *Engine) boatCase() int {
	_, layer := e.ceiling()
	ft, v := e.Wx.BaseM/ftM, e.Wx.VisM // le bateau est au niveau de la mer
	if e.Wx.FogM > 0 {
		v = minKnown(v, e.Wx.FogM)
	}
	switch {
	case e.night(), v > 0 && v < 5*nm, layer && ft < 1000:
		return 3
	case layer && ft < 3000:
		return 2
	}
	return 1
}

// onWeather reçoit la météo de la mission (verrou tenu).
func (a *App) onWeather(m exportMsg) {
	if a.cfg.Source != "dcs" {
		return
	}
	now := time.Now()
	fresh := a.e.Wx.At.IsZero()
	a.e.Wx = weatherOf(m, now)
	// Vent au sol de la mission : meilleur que celui mesuré à l'avion.
	if a.groundWind = !m.Dyn && m.WN != nil && m.WE != nil; a.groundWind {
		a.setWind(*m.WN, *m.WE)
	}
	if q := m.MmHg * 1.33322; a.e.QNH == 0 && q > 900 && q < 1085 {
		a.e.QNH = q
	}
	if fresh {
		log.Printf("Météo de la mission : %q, %s%s", m.Preset, a.e.windText(), trim(a.e.wxText()))
	}
}

func (a *App) setWind(north, east float64) {
	d, k := windFrom(north, east)
	a.e.WindDir, a.e.WindKt, a.e.WindOK = norm360(d-a.e.F.GridVar), k, true
}

// staleWeather oublie la météo quand le script ne l'envoie plus.
func (a *App) staleWeather(now time.Time) {
	if !a.e.Wx.At.IsZero() && now.Sub(a.e.Wx.At) > 15*time.Second {
		a.e.Wx, a.groundWind = Weather{}, false
	}
}
