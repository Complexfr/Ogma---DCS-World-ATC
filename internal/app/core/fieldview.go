package core

import (
	"slices"

	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
)

// FieldInfo describes an airfield for the map and the lists of frequencies.
type FieldInfo struct {
	Map     string       `json:"map"`
	Name    string       `json:"name"`
	Nav     string       `json:"nav"`
	Freqs   []Freq       `json:"freqs"`
	Route   []LandFreqs  `json:"route"`
	Elev    float64      `json:"elev"`
	Rwys    []string     `json:"rwys"`
	Rwy     [2]float64   `json:"rwy"` // from the middle to one end, in NM
	ILS     float64      `json:"ils"`
	Points  []FieldPoint `json:"points"`
	ILSText *string      `json:"ilsText,omitempty"` // only for an airfield that is looked up
}

// Freq is a station and its frequencies. It has no name of its own at the airfield.
type Freq struct {
	Svc  string    `json:"svc"`
	L    []float64 `json:"l"`
	Name *string   `json:"n,omitempty"`
}

// LandFreqs are the frequencies of a country, or of the zones of the player if it has no name.
type LandFreqs struct {
	Land string `json:"land"`
	Here bool   `json:"here"`
	L    []Freq `json:"l"`
}

// FieldPoint is a point of the traffic pattern or of an approach.
type FieldPoint struct {
	Name string  `json:"name"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Rwy  string  `json:"rwy"`
	Next bool    `json:"next"`
}

// FieldView describes an airfield to the window (lock held).
func FieldView(e *atc.Engine, f *geo.Airfield, p *model.Pilot) FieldInfo {
	pts := []FieldPoint{}
	for _, x := range f.Points {
		r := map[string]string{"A": f.RwyA, "B": f.RwyB, "-": "sortie"}[x.Rwy]
		pts = append(pts, FieldPoint{x.Name, x.Pos.X / geo.Nm, x.Pos.Y / geo.Nm, r, x.Key == p.Via})
	}
	end := geo.DirVec(f.Course).Mul(f.Length / geo.Nm)
	arr := 1.0
	if f.ArrCalm == f.RwyB {
		arr = -1
	}
	freqs := []Freq{{Svc: station.Ground, L: f.Freqs(station.Ground)}, {Svc: station.Tower, L: f.Freqs(station.Tower)}, {Svc: station.Approach, L: f.Freqs(station.Approach)}, {Svc: "atis", L: f.AtisFreqs()}}
	if z := geo.ZoneOf[f]; !z.Old {
		freqs = append(freqs, Freq{station.Civil, z.FreqC, &z.Civil}, Freq{station.Military, e.ZoneFreqs(z, station.Military), &z.Military}, Freq{station.Info, z.FreqI, &z.Info})
	}
	freqs = append(freqs, Freq{Svc: station.Auto, L: geo.ZoneOf[f].FreqA})
	for _, s := range geo.Sectors() {
		if s.Map == f.Map && s.Zone != nil {
			freqs = append(freqs, Freq{s.Kind, s.Freqs, new(s.Zone.Station(s.Kind))})
		}
	}
	if s := geo.SideFreqs[f.Map]; s != nil {
		for _, svc := range append(slices.Clip(station.Sides), station.Guard) {
			freqs = append(freqs, Freq{svc, e.StationFreqs(svc), new(e.SideName(svc))})
		}
	}
	return FieldInfo{Map: f.Map, Name: f.Name, Nav: f.NavText(), Freqs: freqs, Route: routeView(e, f), Elev: f.ElevFt, Rwys: f.RunwayNames(), Rwy: [2]float64{end.X, end.Y}, ILS: arr, Points: pts}
}

// routeView lists the frequencies that are common to the whole map: the controls, the flight information and
// the self-announce of each country, the one of the airfield first, then the zones of the player.
func routeView(e *atc.Engine, f *geo.Airfield) []LandFreqs {
	home := geo.ZoneOf[f]
	here, far := []LandFreqs{}, []LandFreqs{}
	for _, z := range geo.Zones {
		if z.Map != f.Map {
			continue
		}
		v := []Freq{}
		if !z.Old {
			for _, svc := range []string{station.Civil, station.Info, station.Military} {
				v = append(v, Freq{svc, e.ZoneFreqs(z, svc), new(z.Station(svc))})
			}
		}
		v = append(v, Freq{Svc: station.Auto, L: z.FreqA})
		if c := (LandFreqs{z.Name, z == home, v}); z == home {
			here = append(here, c)
		} else {
			far = append(far, c)
		}
	}
	mine := []Freq{}
	for _, s := range geo.Sectors() {
		if s.Map == f.Map && s.Zone != nil {
			mine = append(mine, Freq{s.Kind, s.Freqs, new(s.Zone.Station(s.Kind))})
		}
	}
	if len(mine) > 0 {
		far = append(far, LandFreqs{L: mine})
	}
	return append(here, far...)
}
