package analysis

import (
	"time"
)

// ---- In-flight tracking ---------------------------------------------------------

// Leg is the current leg, from one touchdown to the next.
type Leg struct {
	Sum, N  int  // graded messages
	Ifr     bool // instrument approach flown
	Clear   bool // cleared to land
	bolters int
	Tank    string    // tanker followed
	Held    float64   // seconds in position behind it
	Drift   float64   // sum of the speed deviations, in knots
	TankAt  time.Time // last measurement in position
}

func (g *Leg) Radio() float64 { return float64(g.Sum) / float64(max(1, g.N)) }
