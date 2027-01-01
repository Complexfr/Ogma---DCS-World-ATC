package model

import (
	"fmt"
	"math"
	"strings"
	"time"

	"ogma/internal/config"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/traffic"
)

// Landing signal officer's grade: average deviations at three points of the pass.
// The wire caught is not known, so it is never announced.
type Pass struct {
	Glide, line [3]float64 // sums, in degrees
	N           [3]int
	Start, End  time.Time
}

func (s *Pass) Sample(o *traffic.Track, d, c float64, now time.Time) {
	if o.Ground || d > config.Carrier.PassFrom || d < 100 || math.Abs(c) > 0.3*d+60 {
		return
	}
	if now.Sub(s.End) > config.Carrier.PassGap {
		*s = Pass{Start: now}
	}
	s.End = now
	i := 0
	if d < config.Carrier.PassMiddle {
		i = 1
	}
	if d < config.Carrier.PassClose {
		i = 2
	}
	s.Glide[i] += math.Atan2(o.AltFt*geo.Ft-20, d)/geo.Rad - config.Carrier.Glide
	s.line[i] += math.Atan2(c, d) / geo.Rad
	s.N[i]++
}

// Mark is the grade alone, empty if the pass has too few measurements.
func (s *Pass) Mark() string {
	_, g, _ := strings.Cut(s.Grade(), "Paddles, ")
	g, _, _ = strings.Cut(g, ",")
	return g
}

func (s *Pass) Grade() string {
	if s.N[0]+s.N[1]+s.N[2] < 4 {
		return ""
	}
	big, small := 0, 0
	var l []string
	for i, at := range []string{"at the start", "in the middle", "in close"} {
		if s.N[i] == 0 {
			continue
		}
		for j, v := range []float64{s.Glide[i] / float64(s.N[i]), s.line[i] / float64(s.N[i])} {
			lim, names := 0.5, [2]string{"high", "low"}
			if j == 1 {
				lim, names = 1.2, [2]string{"lined up right", "lined up left"}
			}
			w := names[0]
			if v < 0 {
				w = names[1]
			}
			switch v = math.Abs(v); {
			case v > 2*lim:
				big++
				l = append(l, w+" "+at)
			case v > lim:
				small++
				l = append(l, "a little "+w+" "+at)
			}
		}
	}
	g := "O K pass"
	if big > 0 {
		g = "no grade"
	} else if small > 1 {
		g = "fair pass"
	}
	t := s.End.Sub(s.Start).Seconds()
	if len(l) > 3 {
		l = l[len(l)-3:]
	}
	return fmt.Sprintf("Paddles, %s, %s", g, strings.Join(append(l, fmt.Sprintf("groove time %.0f seconds", t)), ", ")) + ", "
}
