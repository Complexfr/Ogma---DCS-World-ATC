package radio

import (
	"time"

	"ogma/internal/app/multi"
	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
)

// Controller screen: a person holds one or more positions, Ogma keeps the others.
// On a held position, Ogma no longer transmits: what it would have said becomes a
// suggestion, to say yourself on SRS or have Ogma say.

type proposal struct {
	Id   int
	at   time.Time
	Key  string // player: "own" or their seat
	x    *multi.Seat
	e    *atc.Engine
	p    *model.Pilot
	Svc  string
	Text string
	seat string // the position, at its airfield
	nth  int    // p.Msgs when it was made
}

// stale: the pilot is now with another airfield, where this message makes no sense.
func (k *proposal) stale() bool { return desk.SeatKey(k.e.State, k.Svc) != k.seat }
