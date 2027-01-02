package atc_test

import (
	"strings"
	"testing"

	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/atc/tactical"
	"ogma/internal/domain/station"
	"ogma/internal/testkit/simkit"
)

// The order in which a distress call is heard, next to what else is going on.
func TestEmergencyOrder(t *testing.T) {
	question := func(t *testing.T, r *simkit.Rig) {
		if r.P.Confirm == nil {
			t.Fatalf("no question pending after %q", r.Last)
		}
	}
	exercise := func(t *testing.T, r *simkit.Rig) {
		if !strings.Contains(r.Last, "simulated flameout") && !strings.Contains(r.Last, "moteur coupé") {
			t.Fatalf("no exercise: %q", r.Last)
		}
	}
	challenge := func(t *testing.T, r *simkit.Rig) {
		if r.E.Codes.AuthState.Wait == nil {
			t.Fatalf("no authentication asked: %q", r.Last)
		}
	}
	distress := func(t *testing.T, r *simkit.Rig) {
		if r.P.UrgentAt.IsZero() {
			t.Fatalf("no distress: %q", r.Last)
		}
	}
	for _, c := range []struct {
		name   string
		french bool
		svc    string // military: with authentication
		first  string
		check  func(*testing.T, *simkit.Rig) // what the first message must have started
		say    string
		want   string // in the answer
		urgent bool   // noted as a distress, which puts an end to the fiction
		phase  string
	}{
		{"a question pending", false, "", "Colt 1-1, in bounce", question, "Colt 1-1, mayday mayday mayday, engine fire", "roger mayday", true, model.PhCleared},
		{"a question pending, in French", true, "", "Colt 1-1, in bounce", question, "Colt 1-1, mayday mayday mayday, feu moteur", "mayday", true, model.PhCleared},
		{"the end of an exercise", false, "", "Colt 1-1, request simulated engine failure", exercise, "Colt 1-1, exercise complete", "Colt 1-1, roger, say your intentions.", false, ""},
		{"the end of an exercise, in French", true, "", "Colt 1-1, demande panne moteur simulée", exercise, "Colt 1-1, exercice panne moteur terminé", "intentions", false, ""},
		{"a real failure during an exercise", false, "", "Colt 1-1, request simulated engine failure", exercise, "Colt 1-1, mayday mayday mayday, engine fire, this is not an exercise", "roger mayday", true, model.PhCleared},
		{"a pan and a descent", false, "", "", nil, "Colt 1-1, pan pan, emergency descent", "roger pan pan, emergency descent approved", false, ""},
		{"a mayday and a descent", false, "", "", nil, "Colt 1-1, mayday mayday mayday, emergency descent", "roger mayday", true, model.PhCleared},
		{"a mayday and a descent, in French", true, "", "", nil, "Colt 1-1, mayday mayday mayday, descente d'urgence", "mayday", true, model.PhCleared},
		{"an authentication asked, then a mayday", false, station.Military, "Georgia Military, Colt 1-1, request tactical", challenge, "Colt 1-1, mayday mayday mayday, engine fire", "roger mayday", true, model.PhCleared},
		{"an authentication asked, then a pan", false, station.Military, "Georgia Military, Colt 1-1, request tactical", challenge, "Colt 1-1, pan pan, fuel leak", "negative, authenticate", false, ""},
		// Known defect, kept as it is until somebody decides: see docs/adr/0009.
		{"a mayday cancelled", false, "", "Colt 1-1, mayday mayday mayday, engine fire", distress, "Colt 1-1, cancel mayday", "roger mayday", true, model.PhCleared},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := simkit.NewRig(t, "inbound")
			r.E.French = c.french
			hear := func(s string) {
				r.Last = ""
				r.E.Hear(r.P, r.E.English(s))
			}
			if c.svc == station.Military {
				auth, err := tactical.NewAuth(model.Auth{On: true, Mode: model.AuthTable}).Normal()
				if err != nil {
					t.Fatal(err)
				}
				r.E.Codes.Auth, r.P.Svc = auth, c.svc
			}
			if c.first != "" {
				hear(c.first)
				c.check(t, r)
				r.Run(4)
			}
			hear(c.say)
			if !strings.Contains(strings.ToLower(r.Last), strings.ToLower(c.want)) {
				t.Errorf("answer %q, want %q", r.Last, c.want)
			}
			if urgent := !r.P.UrgentAt.IsZero(); urgent != c.urgent || urgent && r.P.Confirm != nil {
				t.Errorf("distress %v, question %v", urgent, r.P.Confirm)
			}
			if c.phase != "" && r.P.Phase != c.phase {
				t.Errorf("phase %q, want %q", r.P.Phase, c.phase)
			}
		})
	}
}
