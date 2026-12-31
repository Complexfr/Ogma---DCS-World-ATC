package srs

import (
	"strings"
	"testing"

	"ogma/internal/domain/atc/model"
)

func TestPlaneModes(t *testing.T) {
	for typ, want := range map[string]string{"FA-18C_hornet": "1234", "F-15C": "1234", "F-5E-3": "134", "AJS37": "34", "MiG-29A": "", "MiG-29G": "3",
		"F-86F Sabre": "123", "P-51D-30-NA": "", "SpitfireLFMkIX": "", "Ka-50_3": "", "Su-25T": "", "Inconnu": "3", "M-2000C": "1234", "A-10C_2": "1234", "A-10A": "1234"} {
		if g, _ := model.ModesOf(typ); g != want {
			t.Errorf("%s : %q", typ, g)
		}
	}
	for typ := range PlaneRadios { // each known aircraft has its line
		u, ok := strings.ToUpper(typ), false
		for _, x := range model.PlaneModes {
			ok = ok || strings.HasPrefix(u, x.Key)
		}
		if !ok {
			t.Error("unknown transponder:", typ)
		}
	}
}
