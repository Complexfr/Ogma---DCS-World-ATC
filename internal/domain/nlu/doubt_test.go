package nlu

import "testing"

func TestDeclares(t *testing.T) {
	for s, want := range map[string]bool{
		"Mayday, mayday, mayday": true, "may day, engine fire": true, "pan pan, bird strike": true, "Pan-pan, pan-pan, emergency descent": true,
		"made a made a, engine fire": true, "we are declaring an emergency": true,
		"eject flares": false, "I made a mistake": false, "panel lights on": false, "fire at will": false, "declare your intentions": false,
	} {
		if Declares(s) != want {
			t.Errorf("%q: %t", s, !want)
		}
	}
}

func TestMayAsk(t *testing.T) {
	for _, s := range []string{"we are good to roll out of here", "on voudrait bien bouger vers la piste", "full stop on this one", "all set to get the engines turning", "we would like to start our engines", "ready to shut the engines down"} {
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
		"we are punching out", "flat tire", "both engines down", "all engines down", "we are out of power",
		"both engines out", "my engine just quit", "the engine is dead and we are gliding", "we are ditching", "there has been a collision",
		"total power loss", "we are leaking oil", "we have a problem up here", "we are hit",
		"all engines are down", "the engine went down", "we are losing control", "we are out of control", "we are losing altitude fast",
		"j'ai un problème moteur", "le moteur s'est arrêté", "on a une fuite", "on va amerrir",
	} {
		if MayAsk("words enough here", s) && MayAsk(s, s) {
			t.Errorf("%q is asked", s)
		}
	}
	if MayAsk("we roll out of here", "on ne roule pas") || MayAsk("do not roll", "on roule") {
		t.Error("both the message and its translation must be clean")
	}
}
