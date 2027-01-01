// Package model holds what the controller knows about a pilot and says to them: plain data, without decisions.
package model

import (
	"fmt"
	"math"
	"strings"

	"ogma/internal/domain/aircraft"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/traffic"
)

// Flight phases as seen by ATC.
const (
	PhNew     = "new"
	PhStart   = "startup"
	PhTaxi    = "taxi"
	PhHold    = "hold"
	PhLineup  = "lineup"
	PhTakeoff = "takeoff"
	PhDep     = "departed"
	PhInbound = "inbound"
	PhPattern = "pattern"
	PhCleared = "cleared"
	PhRollout = "rollout"
	PhLeft    = "left"
)

// Hpa: below 1000, the unit is spoken to avoid confusion with inches.
func Hpa(v float64) string {
	n := int(math.Round(v))
	if n < 1000 {
		return fmt.Sprintf("%d hectopascals", n)
	}
	return fmt.Sprint(n)
}

func Trim(s string) string { return strings.TrimSuffix(strings.TrimSpace(s), ",") }

func FinalText(t *traffic.Track, dist float64) string {
	return fmt.Sprintf("%s on %s final", aircraft.Of(t.Type).Spoken, strings.Replace(phrase.Miles(dist), "miles", "mile", 1))
}

var ReSaidCode = phrase.RegexpMust(`\bsquawk(?:ing)? (?:code )?([0-7]{4})\b`)

func StripAgain(s string) string {
	if i := strings.LastIndex(s, "I say again, "); i >= 0 {
		return s[i+13:]
	}
	return s
}
