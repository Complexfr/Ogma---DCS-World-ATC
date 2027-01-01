package srs

import (
	"time"

	"ogma/internal/adapter/online"
)

// Mate is another Ogma on the same server.
type Mate struct {
	Guid, Role, Typ, Pilot, ID string
	Ver                        string // "0.34.3"; empty before that version
	Claim                      bool   // asks for control because of its version, with no person controlling
	Pos                        map[string]float64
	Plans                      string // filed flight plans, encoded
	Side                       string
	Agl                        float64 // height, negative if unknown
	Heli                       bool    // flies a helicopter, according to DCS
	Seen                       time.Time
}

// Before tells whether this Ogma is older than version v.
func (m Mate) Before(v string) bool {
	return online.Newer(v, "0.0.0") && (m.Ver == "" || online.Newer(v, m.Ver))
}

func (m Mate) Name() string {
	if m.Pilot != "" {
		return m.Pilot
	}
	return "un autre joueur"
}
