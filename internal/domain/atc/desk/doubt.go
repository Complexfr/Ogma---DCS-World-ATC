package desk

import (
	"time"

	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
)

// Doubt is a message whose request is not sure, with the requests it may be (docs/adr/0012). It
// leaves the engine through Ports.Doubt, and comes back through Engine.Settle.
type Doubt struct {
	P       *model.Pilot
	Q       nlu.Parsed // what was understood all the same: runway, distance, callsign
	Heard   string     // the message, in the words of the pilot
	Choices []string   // requests that may be proposed, in alphabetical order
	Ground  bool       // the aircraft is on the ground
	Air     bool       // it flies; neither if its position is unknown

	// What Settle compares, to know whether the answer still makes sense.
	Pre   string // what ATC was going to say first
	At    time.Time
	Msgs  int
	Svc   string
	Field *geo.Airfield
}

// Reading is what another program has understood of a message (docs/adr/0014). Only the act and the request are
// taken from it.
type Reading struct {
	Act    nlu.Act // empty: nothing that makes sense
	Intent string
	Sure   bool // nothing to confirm
}

// Wanted is what another program needs to read a message.
type Wanted struct {
	Phase    string // "ground", "air", or empty if unknown
	Asking   string // request that ATC has asked to confirm, empty if there is none
	Readback bool   // ATC waits for a readback
	Intents  []Choice
}

// Choice is a request that a message may make.
type Choice struct {
	ID       string
	Means    string
	Examples []string
}
