package analysis

import (
	"math"

	"ogma/internal/config"
)

type phaseLoad struct {
	Key   string  `json:"key"`
	Name  string  `json:"name"`
	Sec   int     `json:"sec"`
	Said  int     `json:"said"`
	Miss  int     `json:"miss"`  // problem messages, including unanswered instructions
	Mute  int     `json:"mute"`  // unanswered instructions
	React float64 `json:"react"` // median, 0 if not measured
	NR    int     `json:"nr"`
	Gap   float64 `json:"gap"`  // median
	Rate  float64 `json:"rate"` // messages per minute
	Load  int     `json:"load"` // 0 to 100, -1 without enough messages

	reacts, gaps []float64
	all          int
}

// estimate weights the available indicators; missing ones do not count.
func (p *phaseLoad) estimate() {
	p.Load = -1
	if p.Said < 2 {
		return
	}
	sum, w := 0.0, 0.0
	add := func(v, k float64) { sum, w = sum+v*k, w+k }
	if p.NR > 0 {
		add(ramp(p.React, config.Workload.ReactGood, config.Workload.ReactBad), 40)
	}
	add(ramp(float64(p.Miss)/float64(p.Said+p.Mute), 0, config.Workload.MissBad), 30)
	if len(p.gaps) > 0 {
		add(ramp(p.Gap, config.Workload.GapGood, config.Workload.GapBad), 20)
	}
	if p.Sec >= 30 {
		add(ramp(p.Rate, 0, config.Workload.RateBad), 10)
	}
	p.Load = int(math.Round(sum / w * 100))
}
