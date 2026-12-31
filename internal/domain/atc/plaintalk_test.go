package atc_test

import (
	"strings"
	"testing"

	"ogma/internal/testkit/simkit"
)

func TestPlainTalk(t *testing.T) {
	for _, x := range [][3]string{
		{"parking", "how do I get to the runway", "request taxi first"},
		{"far", "what is my altitude", "I read 4000 feet"},
		{"far", "how far is the field", "airfield heading"},
		{"parking", "good morning", "pass your message"},
		{"far", "checking in", "pass your message"},
		{"far", "what number am I", "number 1"},
		{"far", "I have an emergency", "roger mayday"},
		{"far", "I'm on fire", "roger mayday"},
		{"far", "we're going to eject", "roger mayday"},
		{"far", "I can't see the runway", "airfield heading"},
		{"far", "request direct to the field", "airfield heading"},
		{"far", "say position of traffic", "traffic"},
		{"far", "who is ahead of me", "traffic"},
		{"far", "request a different runway", "say requested runway"},
		{"far", "request opposite runway", "say requested runway"},
		{"parking", "is the runway clear", "runway 31 is clear"},
		{"parking", "request left turn after departure", "left turn after departure approved"},
		{"parking", "what frequency for tower", "Batumi Tower frequency"},
		{"parking", "request push", "start-up approved"},
		{"far", "request formation landing", "report point South"},
		{"far", "request altitude change", "say requested level"},
		{"parking", "good morning, request taxi", "taxi to holding point"},
		{"parking", "engine failure", "roger mayday"},
		{"far", "switching to tower", ""},
		{"far", "leaving to the east", "good day"},
	} {
		r := simkit.NewRig(t, x[0])
		r.Hear("Batumi Tower, Colt 1-1, " + x[1])
		if !strings.Contains(r.Last, x[2]) || x[2] == "" && r.Last != "" {
			t.Errorf("%s: %q, want %q", x[1], r.Last, x[2])
		}
	}
}
