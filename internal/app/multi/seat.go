// Package multi shares one ATC between the players of an SRS server or of a group.
package multi

import (
	"slices"
	"time"

	"ogma/internal/adapter/srs"
	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/traffic"
)

// All lists the players of the seat.
func (x *Seat) All() []srs.Peer { return append([]srs.Peer{x.Peer}, x.Mates...) }

// named returns the names under which a flight plan may have been filed.
func (x *Seat) named(me *model.Pilot) (l []string) {
	for _, p := range x.All() {
		l = append(l, p.Name)
	}
	return append(append(l, me.Names...), me.Crew...)
}

// iff returns the aircraft's transponder: the first one SRS knows, and the ident
// from any seat.
func (x *Seat) iff() (v *srs.SrsIFF) {
	for _, p := range x.All() {
		i := p.RadioInfo
		if i == nil || i.IFF == nil || i.IFF.Control == 2 {
			continue
		}
		if v == nil || i.IFF.Status == 2 {
			v = i.IFF
		}
	}
	return
}

// Shared mode: one ATC for all the players of an SRS server. Each player has their
// own engine, which sees the others as traffic. Only the host runs Ogma.

type Seat struct {
	Peer   srs.Peer
	id     string // aircraft identifier in DCS, once found
	Eng    *atc.Engine
	Unit   uint32     // aircraft number in DCS
	Mates  []srs.Peer // other players in the same aircraft
	Host   bool       // the player on this PC: their engine is the window's
	on     srs.Tuning // last frequency used
	Talked time.Time
	chat   string // identifier in the game chat
	chatAt time.Time
	missed time.Time
}

func (x *Seat) is(o traffic.Obs) bool {
	if i := x.Peer.RadioInfo; i != nil && i.UnitID > 0 && o.ID == "x"+phrase.Itoa(i.UnitID) {
		return true
	}
	return o.Pilot != "" && slices.ContainsFunc(x.All(), func(p srs.Peer) bool { return traffic.PilotKey(o.Pilot) == traffic.PilotKey(p.Name) })
}
