package srs

import (
	"strings"
)

// ogma tells whether this connection belongs to an Ogma, not to a player.
func (p *Peer) ogma() bool {
	return p.RadioInfo != nil && (strings.HasPrefix(p.RadioInfo.Unit, oldTag+"-") || p.old())
}

// old recognises an Ogma too old to share control.
func (p *Peer) old() bool {
	return p.RadioInfo != nil && p.RadioInfo.Unit == oldTag && strings.HasPrefix(p.Name, "Ogma ATC")
}

type Peer struct {
	ClientGuid  string
	Name        string
	Coalition   int
	Seat        int
	AllowRecord bool
	RadioInfo   *Info
	Pos         map[string]float64 `json:"LatLngPosition"`
}
