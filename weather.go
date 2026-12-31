package main

import (
	"fmt"
	"log"
	"math"
	"strings"
	"time"
)

// Mission weather, read by OgmaHook.lua. DCS does not export clouds or visibility:
// they come from the loaded mission file. None of this exists with dynamic
// weather, except the temperature.

type Weather struct {
	At     time.Time // zero: weather unknown
	Sky    string    // "", "few", "scattered", "broken", "overcast"
	SkyOK  bool      // clouds known, even if there are none
	BaseM  float64   // cloud base, metres above sea level
	Precip int       // 0 none, 1 rain, 2 thunderstorm, 3 snow, 4 snowstorm
	VisM   float64   // visibility without the fog, 0 if unknown
	FogM   float64   // visibility in the fog, 0 if there is none
	FogTop float64   // fog top, metres above sea level
	Dust   bool
	Temp   *float64 // at sea level
}

// weatherOf translates the script's message: DCS units and codes.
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
			w.Sky = "broken" // light rain presets
		} else { // DCS states 3 to 5 km, 1 to 5 km for the second one
			v := 4000.0
			if n == 2 {
				v = 3000
			}
			w.VisM = minKnown(w.VisM, v)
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

// visibility at the airfield, in metres; 0 if unknown.
func (e *Engine) visibility() float64 {
	if w := &e.Wx; w.FogM > 0 && w.FogTop > e.F.ElevFt*ftM {
		return minKnown(w.VisM, w.FogM)
	}
	return e.Wx.VisM
}

// skyFt is the height of the layer above the airfield, in feet.
func (e *Engine) skyFt() int {
	h := e.Wx.BaseM/ftM - e.F.ElevFt
	if h < 10000 {
		return max(round(h, 100), 100)
	}
	return round(h, 1000)
}

// ceiling: height of the first layer covering more than half the sky.
func (e *Engine) ceiling() (ft int, ok bool) {
	if e.Wx.Sky != "broken" && e.Wx.Sky != "overcast" {
		return 0, false
	}
	return e.skyFt(), true
}

// below tells whether the weather is below a visibility or a ceiling.
func (e *Engine) below(vis float64, ceil int) bool {
	v := e.visibility()
	c, ok := e.ceiling()
	return v > 0 && v < vis || ok && c < ceil
}

// imc: conditions below the visual flight minimums in a control zone (5 km
// visibility, 1500-foot ceiling).
func (e *Engine) imc() bool { return e.below(5000, 1500) }

func (e *Engine) visText() string {
	v := e.visibility()
	switch {
	case v <= 0:
		return ""
	case e.InHg: // American usage: statute miles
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

// wxText: visibility, present weather, clouds, temperature. Empty if unknown.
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

// expected is the approach announced by the ATIS, empty if the weather is unknown.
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

// vfrNotice warns a visual pilot once that the weather does not allow it. Below
// 1500 m or 600 feet, even special VFR is not advised.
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

// boatCase picks the recovery procedure: 3000 feet and 5 NM for Case I, 1000 feet
// for Case II, otherwise Case III, as at night.
func (e *Engine) boatCase() int {
	_, layer := e.ceiling()
	ft, v := e.Wx.BaseM/ftM, e.Wx.VisM // the boat is at sea level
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

// onWeather receives the mission weather (lock held).
func (a *App) onWeather(m exportMsg) {
	if a.cfg.Source != "dcs" {
		return
	}
	now := time.Now()
	fresh := a.e.Wx.At.IsZero()
	a.e.Wx = weatherOf(m, now)
	// Mission surface wind: better than the one measured at the aircraft.
	if a.groundWind = !m.Dyn && m.WN != nil && m.WE != nil; a.groundWind {
		a.setWind(*m.WN, *m.WE)
	}
	if q := m.MmHg * 1.33322; a.e.QNH == 0 && q > 900 && q < 1085 {
		a.e.QNH = q
	}
	if fresh {
		log.Printf("Mission weather: %q, %s%s", m.Preset, a.e.windText(), trim(a.e.wxText()))
	}
}

func (a *App) setWind(north, east float64) {
	d, k := windFrom(north, east)
	a.e.WindDir, a.e.WindKt, a.e.WindOK = norm360(d-a.e.F.GridVar), k, true
}

// staleWeather forgets the weather when the script no longer sends it.
func (a *App) staleWeather(now time.Time) {
	if !a.e.Wx.At.IsZero() && now.Sub(a.e.Wx.At) > 15*time.Second {
		a.e.Wx, a.groundWind = Weather{}, false
	}
}
