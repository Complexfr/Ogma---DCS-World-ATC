package atc_test

import (
	"strings"
	"testing"

	"ogma/internal/config"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/testkit/simkit"
)

// Phrases from a real flight, as recognition wrote them.
func TestRealFlight(t *testing.T) {
	r := simkit.NewRig(t, "hold")
	r.Hear("Batumi Tower, Colt One One, ready for departure.")
	r.Cleared()
	r.Hear("Called One One, it is for a runway training mission.")
	r.Want("closed traffic approved, report downwind")
	r.Hear("Called one one request re-entering the pattern.")
	r.Want("closed traffic approved")
	r.Hear("Colt one one, when airborne, I asked to re-enter in the patel.")
	r.Want("confirm airborne") // "when": not yet
	r.Hear("Called one one, take a goff.")
	if strings.Contains(r.Last, "say again") || strings.Contains(r.Last, "understand") {
		t.Error(r.Last)
	}
	r.S.Place("inbound")
	r.Run(12)
	r.Hear("Com one one requests unrestricted clammed.")
	r.Want("unrestricted climb approved")
	r.Hear("Colt one one, living frequency.")
	r.Want("frequency change approved")
	r.Hear("Bye-bye.")
	if r.Last != "" {
		t.Error(r.Last)
	}
}

// Rest of the same flight, at Sukhumi.
func TestRealFlight2(t *testing.T) {
	r := simkit.NewRig(t, "inbound")
	r.Hear("Batumi Tower, Colt one one, request landing.")
	r.Hear("Batumi Tower, confirm altitude of point east.")
	r.Want("feet or below")
	for s, want := range map[string]string{
		"Colt twenty one hombazz.":                                  "base",
		"Colt one one or Baz.":                                      "base",
		"Control one, kissing off.":                                 "break",
		"Call twenty one, already thirty seconds before the break.": "initial",
		"Court one one requests shutting":                           "shutdown",
		"Shutting F called one one":                                 "shutdown",
		"Control one on Apron Alpha.":                               "shutdown",
		"Georgia military, called one one, requests Sukumi Airport Frequency Approach.": "inbound",
		"Colt one one, negative mode four":                                              "noxp",
		"Colt one one, only mode three":                                                 "noxp",
	} {
		if q := nlu.Parse(s, "Colt 1-1", nil, geo.Batumi); q.Intent != want || q.Score < config.Hearing.Sure {
			t.Errorf("%q: %s %.2f instead of %s (%s)", s, q.Intent, q.Score, want, q.Norm)
		}
	}
	r = simkit.NewRig(t, "parking")
	r.Hear("Batumi Ground, Colt one one requests shutting down")
	r.Want("shutdown approved")
}
