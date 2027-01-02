package atc

import (
	"testing"
	"time"

	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/station"
)

// Who gets a message that another program transcribed: the controllers, or that program. none and exact
// say what happens without, and with, a command of the other program for the same words.
func TestConcerns(t *testing.T) {
	tower, nobody := geo.Batumi.Freqs(station.Tower)[:1], []float64{399.975}
	asked := func(p *model.Pilot) {
		p.LastAt, p.Confirm = p.LastAt.Add(0), &nlu.Parsed{Intent: "taxi", Score: 0.6}
	}
	told := func(p *model.Pilot) {
		p.Last, p.LastKind = "runway 13, cleared for takeoff", "takeoff"
	}
	for _, c := range []struct {
		say         string
		tuned       []float64
		set         func(*model.Pilot)
		none, exact string
	}{
		// The name of an airfield or of a position, on any radio.
		{say: "Batumi Tower, Colt 1-1, request taxi", none: ByName, exact: ByName},
		{say: "Batumi, request start-up", none: ByName, exact: ByName},
		{say: "Kutaisi, inbound", none: ByName, exact: ByName},
		{say: "tower, request start-up", none: ByName, exact: ByName},
		{say: "Ground, Colt 1-1, request taxi", none: ByName, exact: ByName},
		{say: "ground, request taxi", none: ByName, exact: ByName},
		{say: "Batumi Tower, Colt 1-1, request taxi", tuned: nobody, none: ByName, exact: ByName},

		// The ground crew and the other stations of DCS.
		{say: "ground power on"},
		{say: "ground crew, salute"},
		{say: "ground air supply connect"},
		{say: "Chief, request rearming"},
		{say: "Texaco, intent to refuel"},
		{say: "two, engage bandits"},
		{say: "two, join up"},
		{say: "flight, go line abreast"},
		{say: "Axeman, nine line"},
		{say: "Overlord, bogey dope"},
		{say: "Magic, Colt 1-1, bogey dope"},
		{say: "Forge, Colt 1-1, ready for tasking"},
		{say: "Marshal, inbound"},
		{say: ""},

		// The callsign and a clear request, if the radio does not say more.
		{say: "Colt 1-1, request taxi", none: ByCallsign},
		{say: "Colt 1-1, rejoin"},
		{say: "Colt 1-1, request taxi", tuned: nobody},

		// A radio that a position listens to.
		{say: "zorglub gloubi", tuned: tower, none: ByFrequency},
		{say: "two, engage bandits", tuned: tower, none: ByFrequency},
		{say: "two, engage bandits", tuned: nobody},

		// An emergency, in so many words: its name in a command is not one.
		{say: "mayday, engine fire", none: ByEmergency, exact: ByEmergency},
		{say: "pan pan, bird strike", none: ByEmergency, exact: ByEmergency},
		{say: "pan pan, emergency descent", none: ByEmergency, exact: ByEmergency},
		{say: "mayday, engine fire", tuned: nobody},
		{say: "engine fire", none: ByEmergency},
		{say: "we are punching out", none: ByEmergency},
		{say: "flat tire", none: ByEmergency},
		{say: "both engines down", none: ByEmergency},
		{say: "all engines down", none: ByEmergency},
		{say: "we are out of power", none: ByEmergency},
		{say: "eject flares"},
		{say: "I made a mistake"},

		// A question, then an instruction to read back.
		{say: "yes, taxi", set: asked, none: ByQuestion, exact: ByQuestion},
		{say: "cancel taxi", set: asked, none: ByQuestion, exact: ByQuestion},
		{say: "confirm QNH", set: asked},
		{say: "affirm", set: asked, none: ByQuestion, exact: ByQuestion},
		{say: "negative", set: asked, none: ByQuestion, exact: ByQuestion},
		{say: "request taxi", set: asked, none: ByQuestion},
		{say: "two, engage bandits", set: asked},
		{say: "affirm"},
		{say: "cleared for takeoff runway 13", set: told, none: ByReadback},
		{say: "wilco", set: told, none: ByReadback},
		{say: "two, engage bandits", set: told},
		{say: "wilco"},
	} {
		e := New(geo.Batumi)
		now := time.Now()
		e.Now = func() time.Time { return now }
		p := e.Pilot("own", "Colt 1-1")
		p.LastAt = now
		if c.set != nil {
			c.set(p)
		}
		before := *p
		for exact, want := range map[bool]string{false: c.none, true: c.exact} {
			if got := e.Concerns(p, c.say, c.tuned, exact); got != want {
				t.Errorf("%q on %v, exact %t: %q, want %q", c.say, c.tuned, exact, got, want)
			}
		}
		if p.Confirm != before.Confirm || p.Pre != before.Pre || p.Said != before.Said || p.Svc != before.Svc || p.TalkAt != before.TalkAt || p.Callsign != before.Callsign {
			t.Errorf("%q: the pilot changed", c.say)
		}
	}
}

// In French too, and without a trace of the message.
func TestConcernsFrench(t *testing.T) {
	e := New(geo.Batumi)
	e.French, e.Said = true, "avant"
	p := e.Pilot("own", "Colt 1-1")
	for say, want := range map[string]string{
		"Batumi sol, Colt 1-1, demande roulage": ByName,
		"Colt 1-1, demande roulage":             ByCallsign,
		"deux, attaque ma cible":                "",
	} {
		if got := e.Concerns(p, say, nil, false); got != want {
			t.Errorf("%q: %q, want %q", say, got, want)
		}
	}
	if e.Said != "avant" {
		t.Errorf("the message is kept: %q", e.Said)
	}
}

// An old question is not answered any more.
func TestConcernsLate(t *testing.T) {
	e := New(geo.Batumi)
	p := e.Pilot("own", "Colt 1-1")
	p.Confirm, p.LastAt = &nlu.Parsed{Intent: "taxi"}, time.Now().Add(-10*time.Minute)
	if got := e.Concerns(p, "affirm", nil, false); got != "" {
		t.Errorf("affirm after ten minutes: %q", got)
	}
}
