package desk

import (
	"time"

	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
)

// Doubt is a message that ATC did not understand, with the requests it may be (docs/adr/0012). It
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
