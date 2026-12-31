package atc

import (
	"fmt"
	"math"
	"strings"
	"time"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/traffic"
)

// Landing signal officer's grade: average deviations at three points of the pass.
// The wire caught is not known, so it is never announced.
type Pass struct {
	glide, line [3]float64 // sums, in degrees
	n           [3]int
	start, end  time.Time
}

func (s *Pass) sample(o *traffic.Track, d, c float64, now time.Time) {
	if o.Ground || d > 0.75*geo.Nm || d < 100 || math.Abs(c) > 0.3*d+60 {
		return
	}
	if now.Sub(s.end) > 20*time.Second {
		*s = Pass{start: now}
	}
	s.end = now
	i := 0
	if d < 0.45*geo.Nm {
		i = 1
	}
	if d < 0.2*geo.Nm {
		i = 2
	}
	s.glide[i] += math.Atan2(o.AltFt*geo.Ft-20, d)/geo.Rad - 3.5
	s.line[i] += math.Atan2(c, d) / geo.Rad
	s.n[i]++
}

// mark is the grade alone, empty if the pass has too few measurements.
func (s *Pass) mark() string {
	_, g, _ := strings.Cut(s.grade(), "Paddles, ")
	g, _, _ = strings.Cut(g, ",")
	return g
}

func (s *Pass) grade() string {
	if s.n[0]+s.n[1]+s.n[2] < 4 {
		return ""
	}
	big, small := 0, 0
	var l []string
	for i, at := range []string{"at the start", "in the middle", "in close"} {
		if s.n[i] == 0 {
			continue
		}
		for j, v := range []float64{s.glide[i] / float64(s.n[i]), s.line[i] / float64(s.n[i])} {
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
	t := s.end.Sub(s.start).Seconds()
	if len(l) > 3 {
		l = l[len(l)-3:]
	}
	return fmt.Sprintf("Paddles, %s, %s", g, strings.Join(append(l, fmt.Sprintf("groove time %.0f seconds", t)), ", ")) + ", "
}
