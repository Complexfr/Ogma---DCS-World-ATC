package atc

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"ogma/internal/config"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

func New(f *geo.Airfield) *Engine {
	return wire(&desk.State{F: f, Air: &desk.AirReports{}, Tr: traffic.New(f), Pilots: map[string]*model.Pilot{}, Side: map[string]*model.Pilot{},
		Ports: desk.Ports{Now: time.Now, Out: func(*model.Pilot, string) {}, Miss: func(*model.Pilot, string, string) {}, Grade: func(*model.Pilot, model.Grade) {}}})
}

// Words returns the words to favour in speech recognition.
func (e *Engine) Words() []string {
	var l []string
	seen := map[string]bool{}
	add := func(score float64, ws ...string) {
		for _, w := range ws {
			if k := strings.ToLower(w); w != "" && !seen[k] {
				seen[k] = true
				l = append(l, fmt.Sprintf("%s :%.1f", w, score))
			}
		}
	}
	for _, p := range e.Pilots {
		for _, n := range slices.Concat(p.Names, p.Crew) {
			add(HotName, phrase.Spoken(n))
		}
		add(HotName, phrase.Spoken(p.Callsign))
		if w := strings.Fields(phrase.Spoken(p.Callsign)); len(w) > 0 {
			add(HotName, w[0])
		}
	}
	add(HotName, e.F.Name+" Tower", e.F.Name+" Ground", e.F.Name+" Approach", e.F.Name, geo.ZoneOf[e.F].Civil, geo.ZoneOf[e.F].Military, e.SideName(station.Awacs), "bogey dope", "picture", "declare", "Marshal", "Hornet ball")
	for _, f := range geo.Fields {
		if f.Map == e.F.Map && f != e.F.Main() && f.Local(e.F.Lat, e.F.Lon).Len() < config.Radio.FieldsHeard && len(l) < 40 {
			add(HotName, f.Name)
		}
	}
	for _, p := range e.F.Points {
		add(HotName, "point "+p.Name)
		if !nlu.Directions[p.Key] {
			add(HotName, p.Name)
		}
	}
	for _, r := range []string{e.F.RwyA, e.F.RwyB} {
		add(HotPhrase, "runway "+strings.TrimSpace(phrase.Spoken(r)))
	}
	add(HotPhrase, "gear down", "initial", "on final", "downwind", "overhead break", "touch and go", "going around", "ready for departure", "ready for line-up", "request taxi", "request landing", "runway vacated", "holding short", "in sight", "nautical miles")
	return l
}

var HotName, HotPhrase = 1.0, 0.7
