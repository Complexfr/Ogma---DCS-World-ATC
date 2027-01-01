package geo

import (
	"fmt"
	"math"
	"strings"

	"ogma/internal/config"
	"ogma/internal/domain/station"
)

// SideFreqs: frequencies chosen by Ogma, clear of the others on each theatre.
var SideFreqs = func() map[string]map[string][]float64 {
	m := map[string]map[string][]float64{}
	for _, z := range Zones {
		if z.Old || m[z.Map] != nil {
			continue
		}
		m[z.Map] = map[string][]float64{}
		for i, svc := range station.Sides {
			d := float64(i) * 0.5
			m[z.Map][svc] = []float64{pickFreq(z.Map, 141.05+d), pickFreq(z.Map, 265.05+d)}
		}
	}
	// Flight information comes last: the frequencies known to the players do not move.
	for _, z := range Zones {
		if !z.Old {
			z.FreqI = []float64{pickFreq(z.Map, 134.05), pickFreq(z.Map, 282.05)}
		}
	}
	// A single self-announce frequency for each country, or the pilots would not hear one
	// another: in UHF, which some fighters have alone, and in VHF for those of 1944.
	for _, z := range Zones {
		from := 235.05
		if z.Old {
			from = 122.05
		}
		z.FreqA = []float64{pickFreq(z.Map, from)}
	}
	return m
}()

func (a *Airfield) AtisFreqs() []float64 {
	var l []float64
	for _, f := range a.Tower {
		f += config.Radio.AtisShift
		if station.NearGuard(f, config.Radio.GuardNear) {
			f += config.Radio.GuardShift
		}
		l = append(l, math.Round(f*1000)/1000)
	}
	return l
}

func init() {
	for _, m := range SideFreqs {
		m[station.Guard] = station.GuardFreqs
	}
}

// NavText summarises the airfield's beacons.
func (f *Airfield) NavText() string {
	var l []string
	for _, k := range [][2]string{{"t", "TACAN "}, {"v", "VOR "}, {"n", "NDB "}} {
		if v := f.Nav[k[0]]; v != "" {
			l = append(l, k[1]+v)
		}
	}
	return strings.Join(l, "   ")
}

// Freqs returns the frequencies of a position, in MHz: VHF, UHF, then FM.
func (a *Airfield) Freqs(svc string) []float64 {
	var l []float64
	for _, f := range a.Tower {
		f += station.Shift[svc]
		if station.NearGuard(f, config.Radio.GuardNear) {
			f += config.Radio.GuardShift // never on a guard frequency
		}
		l = append(l, math.Round(f*1000)/1000)
	}
	return l
}

// FreqText returns the main frequency, as said on the radio.
func (a *Airfield) FreqText(svc string) string {
	s := strings.TrimRight(fmt.Sprintf("%.3f", a.Freqs(svc)[0]), "0")
	if strings.HasSuffix(s, ".") {
		s += "0"
	}
	return s
}
