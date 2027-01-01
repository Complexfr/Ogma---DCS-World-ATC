package analysis

import "ogma/internal/config"

type Report struct {
	React  float64      `json:"react"` // median
	NR     int          `json:"nr"`
	Mute   int          `json:"mute"`
	Again  int          `json:"again"`
	Over   int          `json:"over"`
	Skills []skill      `json:"skills"`
	Phases []phaseLoad  `json:"phases"`
	Good   []radioPoint `json:"good"`
	Bad    []radioPoint `json:"bad"`
	Reacts []reaction   `json:"reacts"`
}

// Slowest is the phase where replies come clearly later.
func (r *Report) Slowest() *phaseLoad {
	var b *phaseLoad
	for i := range r.Phases {
		if p := &r.Phases[i]; p.NR >= 2 && p.NR < r.NR && p.React > 1.4*r.React && p.React > config.Workload.ReactGood+1 && (b == nil || p.React > b.React) {
			b = p
		}
	}
	return b
}

// Heaviest is the phase with the highest estimated workload.
func (r *Report) Heaviest() *phaseLoad {
	var b *phaseLoad
	for i := range r.Phases {
		if p := &r.Phases[i]; p.Load >= 0 && (b == nil || p.Load > b.Load) {
			b = p
		}
	}
	return b
}
