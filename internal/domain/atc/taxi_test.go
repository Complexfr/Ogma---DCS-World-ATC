package atc_test

import (
	"testing"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/sim"
	"ogma/internal/testkit/simkit"
)

func TestProgressive(t *testing.T) {
	r := simkit.NewRig(t, "parking")
	r.Hear("request progressive taxi")
	r.Want("request taxi first")
	r.Hear("request taxi")
	r.Want("holding point")
	r.Run(25)
	r.Hear("request progressive taxi")
	r.Want("metres")
	r.Run(3)
	r.Hear("Batumi Ground, which way to the runway")
	r.Want("metres")
	// Went off in the wrong direction.
	r.S.Own.Q = []sim.Wp{{P: geo.Batumi.From("13", -1200, -900), Alt: 0, Spd: 25, Tag: ""}}
	r.Until(120, "égaré", r.Said("off your taxi route"))
}
