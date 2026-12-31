package model

import (
	"fmt"
	"math"
	"time"
)

// Score is a scored pass.
type Score struct {
	At     time.Time `json:"at"`
	Who    string    `json:"who"`
	Plane  string    `json:"plane"`
	Weapon string    `json:"weapon"`
	N      int       `json:"n"`     // impacts of the pass
	M      float64   `json:"m"`     // best impact, in metres
	Mean   float64   `json:"mean"`  // salvo average
	Clock  int       `json:"clock"` // clock position, 12 o'clock: long
	At2    string    `json:"on"`    // target
}

func (s Score) French() string {
	t := fmt.Sprintf("Impact à %d m de l'objectif (%s), à %d h, %s.", int(math.Round(s.M)), s.At2, s.Clock, s.Weapon)
	if s.N > 1 {
		t = fmt.Sprintf("%d impacts, le meilleur à %d m de l'objectif (%s), %d m en moyenne, %s.", s.N, int(math.Round(s.M)), s.At2, int(math.Round(s.Mean)), s.Weapon)
	}
	return t
}

const maxScores = 2000

// Rank is a pilot's line: their last ten passes set the ranking.
type Rank struct {
	Who    string  `json:"who"`
	Passes int     `json:"passes"`
	Mean   float64 `json:"mean"`
	Best   float64 `json:"best"`
}
