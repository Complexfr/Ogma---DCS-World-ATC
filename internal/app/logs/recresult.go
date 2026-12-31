package logs

import (
	"strings"
)

type recResult struct {
	Version string   `json:"version"`
	Msgs    []RecMsg `json:"msgs"`
	Auto    []string `json:"auto"` // unprompted messages from ATC
	When    []int    `json:"-"`    // their time, in seconds
}

// Against compares two replays of the same flight.
func (n recResult) Against(o recResult) RecReport {
	r := RecReport{Result: n, Before: o.Version}
	for i, m := range n.Msgs {
		if i >= len(o.Msgs) || o.Msgs[i].Said != m.Said {
			break
		}
		a, b := strings.Join(o.Msgs[i].Got, " / "), strings.Join(m.Got, " / ")
		if sameSay(a) == sameSay(b) {
			r.Same++
			continue
		}
		v, w := "autre", o.Msgs[i].Kind
		if m.Kind == GotOK && w == GotLost {
			v = "mieux"
		} else if m.Kind == GotLost && w != GotLost || m.Kind == gotNone && w == GotOK {
			v = "moins bien"
		}
		r.Diffs = append(r.Diffs, recDiff{T: m.T, Said: m.Said, Old: a, New: b, Verdict: v})
	}
	left := map[string]int{}
	for _, x := range o.Auto {
		left[sameSay(x)]++
	}
	for _, x := range n.Auto {
		if k := sameSay(x); left[k] > 0 {
			left[k]--
		} else {
			r.Diffs = append(r.Diffs, recDiff{New: x, Verdict: "autre"})
		}
	}
	for _, x := range o.Auto {
		if k := sameSay(x); left[k] > 0 {
			left[k]--
			r.Diffs = append(r.Diffs, recDiff{Old: x, Verdict: "autre"})
		}
	}
	return r
}
