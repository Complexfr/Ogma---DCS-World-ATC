package atc

import (
	"strings"

	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
)

// AWACS callsign: the mission's, read by OgmaHook.lua, unless the pilot has
// written one.

func (e *Engine) SideName(svc string) string {
	if svc == station.Awacs && e.Awacs != "" {
		return e.Awacs
	}
	return station.SideNames[svc]
}

// AwacsWord keeps a pronounceable name, without a number: "overlord 1-1" becomes "Overlord".
func AwacsWord(s string) string {
	s = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
			return r
		}
		return ' '
	}, phrase.NoAccents(s))
	w := strings.Fields(strings.ToLower(s))
	n := 0
	for i, x := range w {
		if n += len(x) + 1; n > 21 {
			w = w[:i]
			break
		}
		w[i] = strings.ToUpper(x[:1]) + x[1:]
	}
	return strings.Join(w, " ")
}
