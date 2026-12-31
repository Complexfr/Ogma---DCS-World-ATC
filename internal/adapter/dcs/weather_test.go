package dcs

import (
	"strings"
	"testing"
	"time"

	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/french"
	"ogma/internal/domain/geo"
	"ogma/internal/testkit/simkit"
)

func f64(v float64) *float64 { return &v }

func TestWeatherText(t *testing.T) {
	e := atc.New(geo.Batumi)
	for _, x := range []struct {
		m    ExportMsg
		want string
		imc  bool
	}{
		{ExportMsg{Vis: 80000, Dens: f64(0), T: f64(20)}, "visibility 10 kilometers or more, sky clear, temperature 20", false},
		{ExportMsg{Vis: 80000, Base: 300, Dens: f64(7), Prec: 1, T: f64(-4)}, "visibility 10 kilometers or more, rain, broken clouds 1000 feet, temperature minus 4", true},
		{ExportMsg{Vis: 80000, Base: 2500, Dens: f64(0), Preset: "Preset2", T: f64(20)}, "visibility 10 kilometers or more, few clouds 8200 feet, temperature 20", false},
		{ExportMsg{Vis: 80000, Base: 2500, Preset: "RainyPreset2", T: f64(2)}, "visibility 3000 meters, snow, overcast 8200 feet, temperature 2", true},
		{ExportMsg{Vis: 80000, Dens: f64(0), Dust: 900}, "visibility 900 meters, dust, sky clear", true},
		{ExportMsg{Vis: 80000, Dens: f64(0), Fog: 300, FogTop: 5}, "visibility 10 kilometers or more, sky clear", false}, // below the airfield
		{ExportMsg{Dyn: true, Vis: 80000, Dens: f64(9), T: f64(15)}, "temperature 15", false},
	} {
		e.Wx = WeatherOf(x.m, time.Now())
		if g := model.Trim(e.WxText()); g != x.want || e.Imc() != x.imc {
			t.Errorf("%s, bad weather %v", g, e.Imc())
		}
		french.ToFrench(e.AtisText(), "", func(s string) { t.Error("no translation:", s) })
	}
	e.InHg = true
	e.Wx = WeatherOf(ExportMsg{Vis: 80000, Dens: f64(0), Fog: 3000, FogTop: 100}, time.Now())
	if g := e.AtisText(); !strings.Contains(g, "Expect I L S approach") && !strings.Contains(g, "Expect radar approach") || !strings.Contains(g, "Visibility 2 miles, mist, sky clear") {
		t.Error(g)
	}
}

// In bad weather, the visual pilot is warned once, the carrier changes procedure.
func TestBadWeather(t *testing.T) {
	r := simkit.NewRig(t, "inbound")
	r.E.Wx = WeatherOf(ExportMsg{Vis: 3000, Base: 300, Dens: f64(9)}, time.Now())
	r.Hear("Batumi Tower, Colt 1-1, 12 miles north, inbound for landing")
	if g := r.Last; !strings.Contains(g, "field below V F R minima, visibility 3000 meters, overcast 1000 feet, special V F R approved") {
		t.Error(g)
	}
	if c := r.E.BoatCase(); c != 3 {
		t.Error(c)
	}
	r.E.Wx = WeatherOf(ExportMsg{Vis: 80000, Base: 600, Dens: f64(9)}, time.Now())
	if c := r.E.BoatCase(); c != 2 {
		t.Error(c)
	}
	r.E.Wx = model.Weather{}
	if c := r.E.BoatCase(); c != 1 || r.E.Imc() {
		t.Error(c)
	}
}
