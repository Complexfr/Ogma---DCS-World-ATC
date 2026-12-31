package tactical

import (
	"math"
	"time"

	"ogma/internal/domain/geo"
)

type Shot struct {
	Name    string
	By      string // aircraft that fired it
	Hdg     float64
	P0, P1  geo.Vec
	A0, A1  float64 // metres
	Ground  float64
	T0, T1  time.Time
	Unknown bool
	Bomb    bool
}

// End extends the last known trajectory down to the ground.
func (s *Shot) End() impact {
	i := impact{Pos: s.P1, hdg: s.Hdg, name: s.Name}
	h, dt := s.A1-s.Ground, s.T1.Sub(s.T0).Seconds()
	if dt > 0.01 {
		if vz := (s.A0 - s.A1) / dt; vz > 1 {
			t := math.Min(h/vz, 0.6)
			i.Pos = s.P1.Add(s.P1.Sub(s.P0).Mul(math.Max(t, 0) / dt))
			h -= vz * t
		}
	}
	i.air = h > 60 || reSpread.MatchString(s.Name)
	return i
}
