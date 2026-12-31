package dcs

import (
	"testing"

	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/atc/tactical"
)

func TestAuthRead(t *testing.T) {
	a := model.Auth{Mode: model.AuthTable, Table: "BCDEA\nCDEAB\nDEABC\nEABCD\nABCDE"}
	a, err := a.Normal()
	if err != nil || a.Answer("AB") != "C" || a.Answer("EA") != "B" {
		t.Error(err, a.Answer("AB"), a.Answer("EA"))
	}
	a.Rule = "droite"
	if a.Answer("AA") != "B" || a.Answer("ZZ") != "" {
		t.Error("droite")
	}
	for said, want := range map[string]string{"I authenticate Yankee": "Y", "j'authentifie Québec": "Q", "authenticate x-ray": "X", "Colt 1-1 authenticates whisky": "W", "yankee": "Y", "I authenticate y": "Y", "I authentic eight Romeo": "R", "Je m'authentifie Zoulou": "Z", "I authenticate Sierre": "S"} {
		if !a.Match(model.AuthText(said), want) {
			t.Error(said, model.Letters(model.AuthText(said), want))
		}
	}
	for said, want := range map[string]string{"I authenticate Yankee": "R", "I authenticate Bravo": "Q", "negative": "N"} {
		if a.Match(model.AuthText(said), want) {
			t.Error("accepted:", said, want)
		}
	}
	for _, bad := range []model.Auth{{Mode: model.AuthTable}, {Mode: model.AuthTable, Table: "AAB\n"}, {Mode: model.AuthRamrod, Ramrod: "ABCDEFGHIA"}, {Mode: model.AuthWord, Sign: "flash"}} {
		if _, err := bad.Normal(); err == nil {
			t.Error("accepted:", bad)
		}
	}
	for _, m := range []string{model.AuthTable, model.AuthRamrod, model.AuthWord} {
		if b, err := AuthBoard(tactical.NewAuth(model.Auth{Mode: m})); err != nil || len(b) < 1000 {
			t.Error(m, err)
		}
	}
}
