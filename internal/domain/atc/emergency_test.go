package atc_test

import (
	"strings"
	"testing"

	"ogma/internal/testkit/simkit"
)

// The order in which a distress call is heard, next to what else the pilot says.
func TestEmergencyOrder(t *testing.T) {
	for _, c := range []struct {
		name, place string
		french      bool
		say         []string
		want        string // in the last answer
		urgent      bool   // noted as a distress, which puts an end to the fiction
	}{
		{"with a question pending", "inbound", false, []string{"Colt 1-1, blah the thing", "Colt 1-1, mayday mayday mayday, engine fire"}, "roger mayday", true},
		{"with a question pending, in French", "inbound", true, []string{"Colt 1-1, le truc bidule", "Colt 1-1, mayday mayday mayday, feu moteur"}, "mayday", true},
		{"end of an exercise", "inbound", false, []string{"Colt 1-1, request simulated engine failure", "Colt 1-1, exercise complete"}, "", false},
		{"pan and a descent", "inbound", false, []string{"Colt 1-1, pan pan, emergency descent"}, "roger pan pan, emergency descent approved", false},
		{"mayday and a descent", "inbound", false, []string{"Colt 1-1, mayday mayday mayday, emergency descent"}, "roger mayday", true},
		{"mayday and a descent, in French", "inbound", true, []string{"Colt 1-1, mayday mayday mayday, descente d'urgence"}, "mayday", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := simkit.NewRig(t, c.place)
			r.E.French = c.french
			for _, s := range c.say {
				r.Hear(s)
				r.Run(3)
			}
			if got := strings.Join(r.Out, "\n"); !strings.Contains(strings.ToLower(got), c.want) {
				t.Errorf("no %q in:\n%s", c.want, got)
			}
			if urgent := !r.P.UrgentAt.IsZero(); urgent != c.urgent {
				t.Errorf("distress: %v\n%s", urgent, strings.Join(r.Out, "\n"))
			}
		})
	}
}
