package play

import (
	"strings"
	"time"

	"ogma/internal/adapter/mission"
	"ogma/internal/config"
	"ogma/internal/domain/traffic"
)

// campWatch tracks the mission's units. A unit that disappears while DCS still
// shows the others is destroyed.
type campWatch struct {
	seen  map[string]time.Time // last time each unit was seen
	near  map[string]bool      // close enough to the player to still be exported
	ownAt time.Time
	air   bool // airborne at the last measurement
	upAt  time.Time
	gndAt time.Time
	told  string
	brief bool
}

// unit notes a unit of the mission; own is the player's aircraft. True if the mission was
// restarted: everything is forgotten.
func (w *campWatch) unit(t, own *traffic.Track) (again bool) {
	if old := w.seen[t.Pilot]; !old.IsZero() && t.Seen.Sub(old) > config.Campaign.GoneAfter {
		*w = campWatch{seen: map[string]time.Time{}, near: map[string]bool{}}
		again = true // the unit is back
	}
	w.seen[t.Pilot] = t.Seen
	w.near[t.Pilot] = !t.Land || own != nil && t.Pos.Sub(own.Pos).Len() < config.Campaign.Around
	return
}

// destroyed counts the enemy units that disappeared near the player.
func (w *campWatch) destroyed(now time.Time) (kills, targets int) {
	for n, at := range w.seen {
		if now.Sub(at) < config.Campaign.GoneAfter || !w.near[n] {
			continue
		}
		if strings.HasPrefix(n, mission.FoeName) {
			kills++
		} else if strings.HasPrefix(n, mission.TargetName) {
			targets++
		}
	}
	return
}
