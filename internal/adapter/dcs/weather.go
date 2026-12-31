package dcs

import (
	"fmt"
	"strings"
	"time"

	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
)

// WeatherOf translates the script's message: DCS units and codes.
func WeatherOf(m ExportMsg, now time.Time) model.Weather {
	w := model.Weather{At: now, Temp: m.T}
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
			w.Sky = "broken" // light rain presets
		} else { // DCS states 3 to 5 km, 1 to 5 km for the second one
			v := 4000.0
			if n == 2 {
				v = 3000
			}
			w.VisM = desk.MinKnown(w.VisM, v)
		}
	case p != "" && n >= 0: // name given by DCS: Light Scattered, Scattered, Broken, Overcast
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
		w.Dust, w.VisM = true, desk.MinKnown(w.VisM, m.Dust)
	}
	return w
}
