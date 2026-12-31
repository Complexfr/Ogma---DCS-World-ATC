package dcs

import (
	"testing"

	"ogma/internal/domain/atc"
)

func TestAuthRead(t *testing.T) {
	a := atc.Auth{Mode: atc.AuthTable, Table: "BCDEA\nCDEAB\nDEABC\nEABCD\nABCDE"}
	a, err := a.Normal()
	if err != nil || a.Answer("AB") != "C" || a.Answer("EA") != "B" {
		t.Error(err, a.Answer("AB"), a.Answer("EA"))
	}
	a.Rule = "droite"
	if a.Answer("AA") != "B" || a.Answer("ZZ") != "" {
		t.Error("droite")
	}
	for said, want := range map[string]string{"I authenticate Yankee": "Y", "j'authentifie Québec": "Q", "authenticate x-ray": "X", "Colt 1-1 authenticates whisky": "W", "yankee": "Y", "I authenticate y": "Y", "I authentic eight Romeo": "R", "Je m'authentifie Zoulou": "Z", "I authenticate Sierre": "S"} {
		if !a.Match(atc.AuthText(said), want) {
			t.Error(said, atc.Letters(atc.AuthText(said), want))
		}
	}
	for said, want := range map[string]string{"I authenticate Yankee": "R", "I authenticate Bravo": "Q", "negative": "N"} {
		if a.Match(atc.AuthText(said), want) {
			t.Error("accepted:", said, want)
		}
	}
	for _, bad := range []atc.Auth{{Mode: atc.AuthTable}, {Mode: atc.AuthTable, Table: "AAB\n"}, {Mode: atc.AuthRamrod, Ramrod: "ABCDEFGHIA"}, {Mode: atc.AuthWord, Sign: "flash"}} {
		if _, err := bad.Normal(); err == nil {
			t.Error("accepted:", bad)
		}
	}
	for _, m := range []string{atc.AuthTable, atc.AuthRamrod, atc.AuthWord} {
		if b, err := AuthBoard(atc.NewAuth(atc.Auth{Mode: m})); err != nil || len(b) < 1000 {
			t.Error(m, err)
		}
	}
}
