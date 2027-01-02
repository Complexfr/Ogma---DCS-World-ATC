package radio

import (
	"time"

	"ogma/internal/app/multi"
	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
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
	nth  int // p.Msgs when it was made

	// Where it was made: the pilot may be elsewhere when it is said.
	seat string    // the position, at its airfield
	zone *geo.Zone // en route, its region
	rwy  string    // the runway it is about

	strip *geo.Airfield // the strip in use
}

// stale: the message makes no sense any more. The pilot is with another airfield, or the message
// is about a runway and ATC now uses another strip: the runway has changed, or the route that crossed it is
// forgotten.
func (k *proposal) stale() bool {
	return desk.SeatKey(k.e.State, k.Svc) != k.seat || k.rwy != "" && k.e.F != k.strip && !station.EnRoute(k.Svc) && !station.IsSide(k.Svc)
}

// last: it is still the last message to the pilot, on the position they talk to. A pilot without a frequency
// has not left it, and a sector may have been drawn again.
func (k *proposal) last() bool {
	return k.nth == k.p.Msgs && (k.p.Svc == "" || k.p.Svc == k.Svc) && (k.zone == nil || k.e.Zone(k.p).Key() == k.zone.Key())
}

// pilot is who to say it to: as they were on the position it comes from, if they have left it or were told
// something else. It then goes out on the frequency of that position, and asks for no readback.
func (k *proposal) pilot() *model.Pilot {
	if k.last() {
		return k.p
	}
	q := *k.p
	if q.Svc, q.LastKind = k.Svc, ""; k.zone != nil {
		q.Zone = k.zone
	}
	return &q
}
