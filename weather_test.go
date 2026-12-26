package main

import (
	"strings"
	"testing"
	"time"
)

// Vent de la mission : la piste en service est face au vent, partout.
func TestRunwayIntoWind(t *testing.T) {
	senaki := fieldNamed("Caucase", "Senaki")
	if senaki == nil {
		t.Fatal("Senaki absent")
	}
	e := newEngine(senaki)
	set := func(dir, kt float64) string {
		e.WindOK, e.WindDir, e.WindKt = true, dir, kt
		arr, dep := e.Runways()
		return arr + "/" + dep
	}
	for _, x := range []struct {
		dir, kt float64
		want    string
	}{{270, 8, "27/27"}, {270, 2, "27/27"}, {90, 4, "09/09"}, {180, 12, "09/09"}, {0, 12, "09/09"}, {280, 3, "27/27"}} {
		if g := set(x.dir, x.kt); g != x.want {
			t.Errorf("vent %v/%v : %s au lieu de %s", x.dir, x.kt, g, x.want)
		}
	}
	// Batoumi : arrivées de la mer et départs vers elle, sauf vent établi.
	e.SetField(batumi)
	if g := set(300, 6); g != "13/31" {
		t.Error(g)
	}
	if g := set(300, 9); g != "31/31" {
		t.Error(g)
	}
	if g := set(120, 9); g != "13/13" {
		t.Error(g)
	}
	// Chaque terrain à piste unique : jamais plus de 6 nœuds de vent arrière.
	for _, f := range fields {
		e := newEngine(f)
		for d := 0.0; d < 360; d += 30 {
			e.WindOK, e.WindDir, e.WindKt = true, d, 12
			arr, dep := e.Runways()
			if m := f.calmTail(6); e.tail(arr) > m || e.tail(dep) > m {
				t.Errorf("%s : vent %v, pistes %s %s", f.Name, d, arr, dep)
			}
		}
	}
}

func f64(v float64) *float64 { return &v }

func TestWeatherText(t *testing.T) {
	e := newEngine(batumi)
	for _, x := range []struct {
		m    exportMsg
		want string
		imc  bool
	}{
		{exportMsg{Vis: 80000, Dens: f64(0), T: f64(20)}, "visibility 10 kilometers or more, sky clear, temperature 20", false},
		{exportMsg{Vis: 80000, Base: 300, Dens: f64(7), Prec: 1, T: f64(-4)}, "visibility 10 kilometers or more, rain, broken clouds 1000 feet, temperature minus 4", true},
		{exportMsg{Vis: 80000, Base: 2500, Dens: f64(0), Preset: "Preset2", T: f64(20)}, "visibility 10 kilometers or more, few clouds 8200 feet, temperature 20", false},
		{exportMsg{Vis: 80000, Base: 2500, Preset: "RainyPreset2", T: f64(2)}, "visibility 3000 meters, snow, overcast 8200 feet, temperature 2", true},
		{exportMsg{Vis: 80000, Dens: f64(0), Dust: 900}, "visibility 900 meters, dust, sky clear", true},
		{exportMsg{Vis: 80000, Dens: f64(0), Fog: 300, FogTop: 5}, "visibility 10 kilometers or more, sky clear", false}, // sous le terrain
		{exportMsg{Dyn: true, Vis: 80000, Dens: f64(9), T: f64(15)}, "temperature 15", false},
	} {
		e.Wx = weatherOf(x.m, time.Now())
		if g := trim(e.wxText()); g != x.want || e.imc() != x.imc {
			t.Errorf("%s, mauvais temps %v", g, e.imc())
		}
		toFrench(e.atisText(), "", func(s string) { t.Error("sans traduction :", s) })
	}
	e.InHg = true
	e.Wx = weatherOf(exportMsg{Vis: 80000, Dens: f64(0), Fog: 3000, FogTop: 100}, time.Now())
	if g := e.atisText(); !strings.Contains(g, "Expect I L S approach") && !strings.Contains(g, "Expect radar approach") || !strings.Contains(g, "Visibility 2 miles, mist, sky clear") {
		t.Error(g)
	}
}

// Par mauvais temps, le pilote à vue est prévenu une fois, le porte-avions change de procédure.
func TestBadWeather(t *testing.T) {
	r := newRig(t, "inbound")
	r.e.Wx = weatherOf(exportMsg{Vis: 3000, Base: 300, Dens: f64(9)}, time.Now())
	r.hear("Batumi Tower, Colt 1-1, 12 miles north, inbound for landing")
	if g := r.last; !strings.Contains(g, "field below V F R minima, visibility 3000 meters, overcast 1000 feet, special V F R approved") {
		t.Error(g)
	}
	if c := r.e.boatCase(); c != 3 {
		t.Error(c)
	}
	r.e.Wx = weatherOf(exportMsg{Vis: 80000, Base: 600, Dens: f64(9)}, time.Now())
	if c := r.e.boatCase(); c != 2 {
		t.Error(c)
	}
	r.e.Wx = Weather{}
	if c := r.e.boatCase(); c != 1 || r.e.imc() {
		t.Error(c)
	}
}

// Phrases d'un vrai vol, telles que la reconnaissance les a écrites.
func TestRealFlight(t *testing.T) {
	r := newRig(t, "hold")
	r.hear("Batumi Tower, Colt One One, ready for departure.")
	r.want("cleared for takeoff")
	r.hear("Called One One, it is for a runway training mission.")
	r.want("closed traffic approved, report downwind")
	r.hear("Called one one request re-entering the pattern.")
	r.want("closed traffic approved")
	r.hear("Colt one one, when airborne, I asked to re-enter in the patel.")
	r.want("closed traffic approved")
	r.hear("Called one one, take a goff.")
	if strings.Contains(r.last, "say again") || strings.Contains(r.last, "understand") {
		t.Error(r.last)
	}
	r.s.Place("inbound")
	r.run(12)
	r.hear("Com one one requests unrestricted clammed.")
	r.want("unrestricted climb approved")
	r.hear("Colt one one, living frequency.")
	r.want("frequency change approved")
	r.hear("Bye-bye.")
	if r.last != "" {
		t.Error(r.last)
	}
}

// Suite du même vol, à Soukhoumi.
func TestRealFlight2(t *testing.T) {
	r := newRig(t, "inbound")
	r.hear("Batumi Tower, Colt one one, request landing.")
	r.hear("Batumi Tower, confirm altitude of point east.")
	r.want("feet or below")
	for s, want := range map[string]string{
		"Colt twenty one hombazz.":                                  "base",
		"Colt one one or Baz.":                                      "base",
		"Control one, kissing off.":                                 "break",
		"Call twenty one, already thirty seconds before the break.": "initial",
		"Court one one requests shutting":                           "shutdown",
		"Shutting F called one one":                                 "shutdown",
		"Control one on Apron Alpha.":                               "shutdown",
		"Georgia military, called one one, requests Sukumi Airport Frequency Approach.": "inbound",
		"Colt one one, negative mode four":                                              "noxp",
		"Colt one one, only mode three":                                                 "noxp",
	} {
		if q := parse(s, "Colt 1-1", nil, batumi); q.Intent != want || q.Score < sureScore {
			t.Errorf("%q : %s %.2f au lieu de %s (%s)", s, q.Intent, q.Score, want, q.Norm)
		}
	}
	r = newRig(t, "parking")
	r.hear("Batumi Ground, Colt one one requests shutting down")
	r.want("shutdown approved")
}
