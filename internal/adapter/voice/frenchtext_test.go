package voice

import (
	"strings"
	"testing"
	"testing/quick"
)

// What the French voice reads: numbers, runways and abbreviations in full.
func TestSpokenFrench(t *testing.T) {
	for n, want := range map[int]string{
		-5: "moins cinq", 0: "zéro", 16: "seize", 21: "vingt et un", 70: "soixante-dix", 71: "soixante et onze", 80: "quatre-vingt", 81: "quatre-vingt-un",
		91: "quatre-vingt-onze", 99: "quatre-vingt-dix-neuf", 100: "cent", 101: "cent un", 271: "deux cent soixante et onze", 1000: "mille", 1980: "mille neuf cent quatre-vingt",
		3500: "trois mille cinq cent", 21000: "vingt et un mille", 1234567: "un deux trois quatre cinq six sept",
	} {
		if s := frNumber(n); s != want {
			t.Errorf("%d: %q instead of %q", n, s, want)
		}
	}
	for s, want := range map[string]string{
		"Colt 1-1, piste 13L, autorisé décollage, vent 290, 6 nœuds": "Colt un un, piste treize gauche, autorisé décollage, vent deux cent quatre-vingt-dix, six nœuds",
		"contactez Tour sur 131.250":                                 "contactez Tour sur cent trente et un décimale deux cinq zéro",
		"QNH 1013, transpondeur 0421":                                "cu enne ache mille treize, transpondeur zéro quatre deux un",
		"piste 07R, piste 22C":                                       "piste zéro sept droite, piste vingt-deux centrale",
	} {
		if x := spokenFr(s); x != want {
			t.Errorf("%q\n read %q\n want %q", s, x, want)
		}
	}
}

func TestFrenchPhonemes(t *testing.T) {
	for w, want := range map[string]string{
		"autorisé": "otɔʁize", "décollage": "dekɔlaʒ", "aujourd'hui": "oʒuʁdɥi", "bonjour": "bɔ̃ʒuʁ", "fille": "fij", "oiseau": "wazo",
		"chaud": "ʃo", "gagner": "ɡaɲe", "avions": "avjɔ̃", "montagne": "mɔ̃taɲ", "feu": "fø", "guide": "ɡid",
		"starfighter": "staʁfajtœʁ", "super": "sypɛʁ", "skyhawk": "skajok", "wulf": "vulf",
	} {
		if s := frPhones(w, false); s != want {
			t.Errorf("%s: %q instead of %q", w, s, want)
		}
	}
	// One sentence each, with the liaison and the stress.
	l := phonemizeFr("les avions. au revoir, merci")
	if len(l) != 2 || string(l[0]) != "le zavjˈɔ̃." || string(l[1]) != "o ʁəvwˈaʁ, mɛʁsˈi." {
		t.Errorf("%q", l)
	}
	if len(phonemizeFr("")) != 0 || len(phonemizeFr("...")) != 0 {
		t.Error("silence is read")
	}
}

// Whatever is written, reading it does not crash.
func TestFrenchAnything(t *testing.T) {
	if err := quick.Check(func(s string, n int) bool {
		phonemizeFr(spokenFr(s))
		return !strings.ContainsAny(frNumber(n%2_000_000), "0123456789")
	}, nil); err != nil {
		t.Error(err)
	}
}
