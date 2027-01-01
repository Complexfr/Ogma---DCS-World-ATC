package dcs

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"ogma/internal/domain/aircraft"
	"ogma/internal/domain/traffic"
)

type tacObj struct {
	lon, lat, alt     float64
	agl               float64 // -1 if unknown
	typ, name, pilot  string
	side              string
	hdg               float64
	haveLon, haveLat  bool
	haveAlt, reported bool
}

// Acmi decodes the ACMI 2.x text stream.
type Acmi struct {
	refLon, refLat float64
	Delay          float64 // broadcast delay in seconds, 10 min by default in multiplayer
	Author         string  // player whose DCS produces the stream
	objs           map[string]*tacObj
}

func splitProps(s string) []string {
	var l []string
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '\\' && i+1 < len(s):
			i++
			b.WriteByte(s[i])
		case s[i] == ',':
			l = append(l, b.String())
			b.Reset()
		default:
			b.WriteByte(s[i])
		}
	}
	return append(l, b.String())
}

// number reads a number of the stream. Go also accepts "NaN", "Inf" and huge numbers: the
// state sent to the window could not be written with them.
func number(s string) (float64, bool) {
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || !(math.Abs(f) < 1e12) {
		return 0, false
	}
	return f, true
}

func (a *Acmi) Line(s string) {
	if a.objs == nil {
		a.objs = map[string]*tacObj{}
	}
	if s == "" || s[0] == '#' || strings.HasPrefix(s, "//") {
		return
	}
	if s[0] == '-' {
		delete(a.objs, s[1:])
		return
	}
	p := splitProps(s)
	if len(p) < 2 {
		return
	}
	if p[0] == "0" {
		a.global(p[1:])
		return
	}
	o := a.objs[p[0]]
	if o == nil {
		o = &tacObj{agl: -1}
		a.objs[p[0]] = o
	}
	for _, x := range p[1:] {
		if k, v, ok := strings.Cut(x, "="); ok {
			a.update(o, k, v)
		}
	}
}

// global reads the properties of the whole stream.
func (a *Acmi) global(p []string) {
	for _, x := range p {
		k, v, _ := strings.Cut(x, "=")
		f, _ := number(v)
		switch k {
		case "ReferenceLongitude":
			a.refLon = f
		case "ReferenceLatitude":
			a.refLat = f
		case "PlaybackDelay":
			a.Delay = f
		case "Author":
			a.Author = v
		}
	}
}

// update changes one property of an object.
func (a *Acmi) update(o *tacObj, k, v string) {
	switch k {
	case "T":
		a.move(o, strings.Split(v, "|"))
	case "AGL":
		if f, ok := number(v); ok {
			o.agl = f
		}
	case "Type":
		o.typ = v
	case "Name":
		o.name = v
	case "Coalition":
		o.side = v
	case "Heading":
		o.hdg, _ = number(v)
	case "Pilot":
		o.pilot = v
	}
}

// move reads a position: longitude, latitude and altitude. An empty value has not changed.
func (a *Acmi) move(o *tacObj, t []string) {
	set := func(i int, dst *float64, have *bool, off float64) {
		if i < len(t) && t[i] != "" {
			if f, ok := number(t[i]); ok {
				*dst, *have = f+off, true
			}
		}
	}
	set(0, &o.lon, &o.haveLon, a.refLon)
	set(1, &o.lat, &o.haveLat, a.refLat)
	set(2, &o.alt, &o.haveAlt, 0)
}

func (a *Acmi) Objects() (l, ships []traffic.Obs) {
	for id, o := range a.objs {
		if !o.haveLon || !o.haveLat || !o.haveAlt {
			continue
		}
		x := traffic.Obs{ID: "t" + id, Type: o.name, Pilot: o.pilot, Lat: o.lat, Lon: o.lon, AltM: o.alt, AGLm: o.agl, Side: o.side, Hdg: o.hdg}
		switch k := strings.Split(o.typ, "+"); {
		case slices.Contains(k, "Air"):
			if slices.Contains(k, "Rotorcraft") {
				aircraft.Rotor(x.Type)
			}
			l = append(l, x)
		case slices.Contains(k, "Ground") && !slices.Contains(k, "Static"):
			x.Land = true
			ships = append(ships, x)
		case slices.Contains(k, "Sea"):
			ships = append(ships, x)
		}
	}
	return
}
