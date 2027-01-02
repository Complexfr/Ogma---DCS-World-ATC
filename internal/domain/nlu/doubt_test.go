package nlu

import "testing"

func TestMayAsk(t *testing.T) {
	for _, s := range []string{"we are good to roll out of here", "on voudrait bien bouger vers la piste", "full stop on this one"} {
		if !MayAsk(s, s) {
			t.Errorf("%q is not asked", s)
		}
	}
	for _, s := range []string{
		"", "roll",
		"do not roll out", "we don't want to roll", "we dont want to roll", "cancel the roll out", "unable to roll out", "never mind the roll",
		"on ne roule pas", "je n'ai rien pour rouler", "annulez le roulage", "négatif pour le roulage", "sans rouler",
		"we lost an engine", "pan pan pan", "smoke in the cockpit", "may day may day", "bingo in two minutes", "hydraulics are gone",
		"on a un moteur en feu", "fumée dans le cockpit", "on n'a plus de carburant", "moteur en panne", "déclarons une urgence",
	} {
		if MayAsk("words enough here", s) && MayAsk(s, s) {
			t.Errorf("%q is asked", s)
		}
	}
	if MayAsk("we roll out of here", "on ne roule pas") || MayAsk("do not roll", "on roule") {
		t.Error("both the message and its translation must be clean")
	}
}
