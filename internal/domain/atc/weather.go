package atc

import (
	"fmt"
	"math"
	"time"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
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

func MinKnown(a, b float64) float64 {
	if a <= 0 {
		return b
	}
	return min(a, b)
}

const ftM = 0.3048

// visibility at the airfield, in metres; 0 if unknown.
func (e *Engine) visibility() float64 {
	if w := &e.Wx; w.FogM > 0 && w.FogTop > e.F.ElevFt*ftM {
		return MinKnown(w.VisM, w.FogM)
	}
	return e.Wx.VisM
}

// skyFt is the height of the layer above the airfield, in feet.
func (e *Engine) skyFt() int {
	h := e.Wx.BaseM/ftM - e.F.ElevFt
	if h < 10000 {
		return max(phrase.Round(h, 100), 100)
	}
	return phrase.Round(h, 1000)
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
func (e *Engine) Imc() bool { return e.below(5000, 1500) }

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

// WxText: visibility, present weather, clouds, temperature. Empty if unknown.
func (e *Engine) WxText() string {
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
	case !e.Imc():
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
	if p.svfr || p.IFR.On || !e.Imc() {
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

// BoatCase picks the recovery procedure: 3000 feet and 5 NM for Case I, 1000 feet
// for Case II, otherwise Case III, as at night.
func (e *Engine) BoatCase() int {
	_, layer := e.ceiling()
	ft, v := e.Wx.BaseM/ftM, e.Wx.VisM // the boat is at sea level
	if e.Wx.FogM > 0 {
		v = MinKnown(v, e.Wx.FogM)
	}
	switch {
	case e.night(), v > 0 && v < 5*geo.Nm, layer && ft < 1000:
		return 3
	case layer && ft < 3000:
		return 2
	}
	return 1
}
