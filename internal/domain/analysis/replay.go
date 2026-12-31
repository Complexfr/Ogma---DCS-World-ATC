package analysis

import (
	"time"
)

// Trail is the trajectory of a session. Each point: seconds since T0, latitude,
// longitude, feet, knots, track.
type Trail struct {
	Map string                `json:"map"`
	T0  string                `json:"t0"` // PC clock time
	Own [][6]float64          `json:"own"`
	Oth map[string]*TrailMate `json:"oth"`

	At, Mate time.Time `json:"-"`
	Saved    int       `json:"-"` // points already written
	Start    time.Time `json:"-"`
}

type TrailMate struct {
	Type string       `json:"type"`
	P    [][4]float64 `json:"p"` // seconds, latitude, longitude, feet
}
