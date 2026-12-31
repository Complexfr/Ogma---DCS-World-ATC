package mission

import (
	"slices"
)

type mizPlane struct {
	ID           string `json:"id"`
	Helo         bool   `json:"h"`
	Fly          bool   `json:"fly"`
	Fuel         float64
	Flare, Chaff int
	W, L, Z, V   float64
	Mhz          float64
	Radio        map[string][]float64
	Prop         map[string]any
	Eplrs        bool
}

func (p *mizPlane) uhf() bool {
	for _, r := range p.Radio {
		if slices.ContainsFunc(r, func(f float64) bool { return band(f) == 3 }) {
			return true
		}
	}
	return false
}
