package atc_test

import (
	"strings"
	"testing"

	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/french"
	"ogma/internal/testkit/simkit"
)

// The readback prompted in French is understood like the English one.
func TestFrenchProcedures(t *testing.T) {
	r := simkit.NewRig(t, "inbound")
	r.E.French = true
	for in, want := range map[string]string{
		"Batoumi tour, Colt 1-1, munition coincée, demande approche directe": "munition coincée",
		"Colt 1-1, demande prise de brin":                                    "brin d'entrée de piste",
		"Colt 1-1, turbulence forte à 5000 pieds":                            "turbulence forte à",
		"Colt 1-1, vol d'oiseaux près de la piste":                           "risque aviaire modéré",
		"Colt 1-1, freinage mauvais":                                         "freinage mauvais",
		"Colt 1-1, demande arrivée sans radio":                               "arrivée sans radio approuvée",
	} {
		r.P.Phase, r.P.Nordo = model.PhPattern, false
		r.Run(30)
		r.Hear(french.FromFrench(in))
		r.Want(want)
	}
	if s := r.E.InFrench("atis", r.E.AtisText(), ""); strings.Contains(s, "report") || strings.Contains(s, "bird") {
		t.Error(s)
	}
}
