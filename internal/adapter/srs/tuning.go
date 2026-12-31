package srs

import (
	"math"
)

// Tuning is a frequency and its modulation (0: AM, 1: FM).
type Tuning struct {
	Hz  float64
	Mod int
}

func (t Tuning) MHz() float64 { return math.Round(t.Hz/1000) / 1000 }
