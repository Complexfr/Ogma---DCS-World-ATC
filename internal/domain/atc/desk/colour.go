package desk

import "ogma/internal/config"

// Colour is the state of a military airfield, from the visibility and the lowest layer that
// covers three eighths of the sky or more. Empty if the weather is unknown.
func (e *Met) Colour() string {
	if !e.Wx.SkyOK && e.visibility() <= 0 {
		return ""
	}
	w := config.Weather
	for _, c := range []struct {
		name string
		vis  float64
		ceil int
	}{
		{"blue", w.BlueVisibility, w.BlueCeiling}, {"white", w.WhiteVisibility, w.WhiteCeiling}, {"green", w.GreenVisibility, w.GreenCeiling},
		{"yellow", w.YellowVisibility, w.YellowCeiling}, {"amber", w.AmberVisibility, w.AmberCeiling},
	} {
		if v := e.visibility(); (v <= 0 || v >= c.vis) && (!e.layered() || e.skyFt() >= c.ceil) {
			return c.name
		}
	}
	return "red"
}

// layered: a layer covers three eighths of the sky or more.
func (e *Met) layered() bool {
	return e.Wx.Sky == "scattered" || e.Wx.Sky == "broken" || e.Wx.Sky == "overcast"
}
