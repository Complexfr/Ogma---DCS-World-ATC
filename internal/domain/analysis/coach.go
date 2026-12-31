package analysis

import (
	"time"
)

// Instructor: a spoken review once the aircraft has stopped after a flight, also
// written in the debriefing. It only judges what Ogma measures: radio, approach,
// touchdown and weapon releases.

const ByCoach = "Instructeur"

// Approach describes the last final: the last three miles.
type Approach struct {
	Lo, Hi float64 // ground speeds
	Drop   float64 // steepest descent, ft/min
	Off    float64 // largest centreline deviation between 2 miles and the threshold, metres
	N      int
}

// CoachState tracks the current flight.
type CoachState struct {
	Air  time.Time // airborne since
	Flew bool      // a real flight took place, not commented on yet
	Stop time.Time // stopped since
	App  Approach
	Shot int // passes graded before the flight
}

func Join(l []string, sep string) string {
	s := ""
	for i, x := range l {
		if i > 0 {
			s += sep
		}
		s += x
	}
	return s
}

// CoachFaults: advice for each radio fault, in English and in French.
var CoachFaults = map[string][2]string{
	"incompris":       {"Use short phrases: station, callsign, request.", "Fais des phrases courtes : station, indicatif, demande."},
	"indicatif":       {"Say your callsign on every call.", "Dis ton indicatif à chaque message."},
	"collationnement": {"Read back the runway, the clearance, headings and altitudes.", "Répète la piste, l'autorisation, les caps et les altitudes."},
	"mots":            {"Use affirm, roger and wilco instead of yes and okay.", "Dis affirm, roger et wilco plutôt que yes et OK."},
	"station":         {"On the first call, name the station you are calling.", "Au premier appel, nomme la station que tu appelles."},
	"long":            {"Keep your calls shorter.", "Fais des messages plus courts."},
}
