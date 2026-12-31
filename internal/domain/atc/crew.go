package atc

import (
	"regexp"
	"strconv"
	"strings"

	"ogma/internal/domain/geo"
)

var reMileCall = regexp.MustCompile(`(?i)(\d+) (?:mile|nautiques?|milles?) (?:en )?(final|initial)`)

// Reached tells whether the aircraft really is where the phrase says.
func (e *Engine) Reached(p *Pilot, s string) bool {
	o := e.Tr.Own
	if o == nil || p.Rwy == "" {
		return true
	}
	leg, d := o.Leg(e.F, p.Rwy)
	low := strings.ToLower(s)
	if m := reMileCall.FindStringSubmatch(s); m != nil {
		n, _ := strconv.ParseFloat(m[1], 64)
		x, _ := e.F.Rel(p.Rwy, o.Pos)
		return x < (n+0.6)*geo.Nm && (leg == "final" || m[2] == "initial")
	}
	for k, w := range map[string]string{"downwind": "downwind", "vent arrière": "downwind", "base": "base", "final": "final"} {
		if strings.Contains(low, k) {
			return leg == w && (w != "final" || d < 6*geo.Nm)
		}
	}
	return true
}
