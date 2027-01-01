package geo

import (
	"fmt"
	"math"
	"math/rand"
	"ogma/internal/config"
	"slices"
	"strings"

	"ogma/internal/domain/station"
)

// Zone is a country of a map: its en-route agencies and its practices. The names of the
// fields are those of assets/config/theatres.ini.
type Zone struct {
	Map                string   `ini:"-"`
	Name               string   `ini:"-"`
	Old                bool     `ini:"-"` // era without en-route control or transponder
	Civil, Military    string   // radio callsigns of its controls
	Oat                bool     // the country uses the terms OAT and GAT
	VfrMax             int      `unit:"ft"` // visual flight ceiling
	VfrCodes           []string // transponder in visual flight; the second one is for high altitude
	American           bool     // phraseology and units of the United States
	Fields             []string
	East               float64 // airfields east of this longitude, in addition to Fields
	TransitionAltitude int     `unit:"ft"` // published, 0 otherwise
	TransitionLevel    int
	FreqC              []float64 `ini:"-"`
	FreqM              []float64 `ini:"-"`
}

var takenFreqs = func() map[string][]float64 {
	m := map[string][]float64{}
	for _, f := range Fields {
		for _, svc := range []string{station.Tower, station.Ground, station.Approach} {
			m[f.Map] = append(m[f.Map], f.Freqs(svc)...)
		}
	}
	return m
}()

// pickFreq picks a free frequency of the theatre, away from the others.
func pickFreq(m string, from float64) float64 {
	for v := from; ; v += 0.35 {
		v = math.Round(v*1000) / 1000
		if !slices.ContainsFunc(takenFreqs[m], func(x float64) bool { return math.Abs(x-v) < 0.1 }) {
			takenFreqs[m] = append(takenFreqs[m], v)
			return v
		}
	}
}

var ZoneOf = func() map[*Airfield]*Zone {
	m := map[*Airfield]*Zone{}
	for _, f := range Fields {
		var last *Zone
		for _, z := range Zones {
			if z.Map != f.Map {
				continue
			}
			last = z
			if slices.Contains(z.Fields, f.Name) || z.East > 0 && f.Lon > z.East {
				break
			}
		}
		for _, s := range f.Strips {
			m[s] = last
		}
	}
	return m
}()

func (z *Zone) Freqs(svc string) []float64 {
	if svc == station.Military {
		return z.FreqM
	}
	return z.FreqC
}

func (z *Zone) Station(svc string) string {
	if svc == station.Military {
		return z.Military
	}
	return z.Civil
}

// RegimeText says the flight rules the way the country says them.
func (z *Zone) RegimeText(reg, rule string) string {
	n := map[string]string{station.Visual: "V F R", station.Instrument: "I F R", station.Tactical: "tactical"}[rule]
	switch {
	case z.American && rule == station.Tactical:
		return "cleared to operate in the range, military assumes responsibility for separation"
	case z.American:
		return n
	case z.Oat && reg == station.CAM:
		return "operational air traffic " + n
	case z.Oat:
		return "general air traffic " + n
	case reg == station.CAM:
		return "military " + n
	}
	return "civil " + n
}

// VfrCode is the common code for visual flight. "0060-0077" is one of these codes at random,
// each digit between the two.
func (z *Zone) VfrCode(altFt float64) string {
	c := z.VfrCodes[0]
	if len(z.VfrCodes) > 1 && altFt >= config.Transponder.VfrHigh {
		c = z.VfrCodes[1]
	}
	from, to, ok := strings.Cut(c, "-")
	if !ok {
		return c
	}
	b := []byte(from)
	for i := range b {
		if to[i] > from[i] {
			b[i] += byte(rand.Intn(int(to[i]-from[i]) + 1))
		}
	}
	return string(b)
}

func RouteInfo(f *Airfield) string {
	z := ZoneOf[f]
	if z.Old {
		return ""
	}
	return fmt.Sprintf(" En route : %s %s, %s %s.", z.Civil, station.Mhz(z.FreqC[:1]), z.Military, station.Mhz(z.FreqM[:1]))
}
