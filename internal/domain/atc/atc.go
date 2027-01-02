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

// New makes an engine nobody listens to: it computes a text or a frequency, replays a flight, or
// serves a test, which connects what it needs.
func New(f *geo.Airfield) *Engine { return Open(f, desk.Ports{}) }

// Open makes the engine of a player, on the airfield f. Every engine is made here: a port left nil
// gets an answer that does nothing, if the engine always calls it.
func Open(f *geo.Airfield, p desk.Ports) *Engine {
	if p.Now == nil {
		p.Now = time.Now
	}
	if p.Out == nil {
		p.Out = func(*model.Pilot, string) {}
	}
	if p.Miss == nil {
		p.Miss = func(*model.Pilot, string, string) {}
	}
	if p.Grade == nil {
		p.Grade = func(*model.Pilot, model.Grade) {}
	}
	return wire(&desk.State{Ports: p, World: desk.World{Air: &desk.AirReports{}}, F: f, Tr: traffic.New(f), Pilots: map[string]*model.Pilot{}, Side: map[string]*model.Pilot{}})
}

// Renew starts a new session on the same airfield. The way out of the engine, the scores of the
// range and the phrases confirmed stay; the options are applied again by the caller, and the rest is forgotten.
func (e *Engine) Renew() *Engine {
	n := Open(e.F, e.Ports)
	n.Book, n.Agreed = e.Book, e.Agreed
	return n
}

// Share gives this engine, which serves another player, what it has in common with the engine m of the
// player who runs Ogma: the options, the weather and the world. The rest belongs to each player.
func (e *Engine) Share(m *Engine) {
	e.Options, e.Conditions, e.World, e.Camp = m.Options, m.Conditions, m.World, m.Camp
	e.WindDir = geo.Norm360(m.WindDir + m.F.GridVar - e.F.GridVar) // magnetic, at this airfield
	e.Moods = false                                                // the other players hear the standard controllers
	e.Freqs.Guest = true
}

// favour adds words to l, each one once, with its score.
func favour(l *[]string) func(score float64, ws ...string) {
	seen := map[string]bool{}
	return func(score float64, ws ...string) {
		for _, w := range ws {
			if k := strings.ToLower(w); w != "" && !seen[k] {
				seen[k] = true
				*l = append(*l, fmt.Sprintf("%s :%.1f", w, score))
			}
		}
	}
}

// Terms returns the words to favour in the recognition of another program, without their score. It holds
// no name of a player: that program may send them to a service.
func (e *Engine) Terms(callsign string) (l []string) {
	add := favour(&l)
	add(HotName, phrase.Spoken(callsign))
	e.terms(&l, add)
	for i, w := range l {
		l[i] = w[:strings.LastIndex(w, " :")]
	}
	return l
}

// Words returns the words to favour in speech recognition.
func (e *Engine) Words() (l []string) {
	add := favour(&l)
	for _, p := range e.Pilots {
		for _, n := range slices.Concat(p.Names, p.Crew) {
			add(HotName, phrase.Spoken(n))
		}
		add(HotName, phrase.Spoken(p.Callsign))
		if w := strings.Fields(phrase.Spoken(p.Callsign)); len(w) > 0 {
			add(HotName, w[0])
		}
	}
	e.terms(&l, add)
	return l
}

// terms adds the stations, the places and the phrases.
func (e *Engine) terms(l *[]string, add func(score float64, ws ...string)) {
	add(HotName, e.F.Name+" Tower", e.F.Name+" Ground", e.F.Name+" Approach", e.F.Name, e.SideName(station.Awacs), "bogey dope", "picture", "declare", "Marshal", "Hornet ball")
	add(HotName, geo.EnrouteNames(e.F)...)
	for _, f := range geo.Fields {
		if f.Map == e.F.Map && f != e.F.Main() && f.Local(e.F.Lat, e.F.Lon).Len() < config.Radio.FieldsHeard && len(*l) < 40 {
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
}

var HotName, HotPhrase = 1.0, 0.7
