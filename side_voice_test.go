package main

import (
	"os"
	"strings"
	"testing"
)

// Les demandes à l'AWACS et au porte-avions passent-elles la reconnaissance vocale ?
func TestSideVoice(t *testing.T) {
	d := os.Getenv("OGMA_MODELS")
	if d == "" {
		t.Skip("modèles absents")
	}
	if err := loadSherpa(d + "/lib"); err != nil {
		t.Fatal(err)
	}
	fr, err := newSynthFile("/tmp/m/vits-piper-fr_FR-tom-medium", "fr_FR-tom-medium.onnx", 2)
	if err != nil {
		t.Fatal(err)
	}
	en, err := newSynth(d+"/tts", 2)
	if err != nil {
		t.Fatal(err)
	}
	r, err := newRecognizer(d+"/stt", 4)
	if err != nil {
		t.Fatal(err)
	}
	ok, n := map[string]int{}, 0
	for i, m := range [][3]string{
		{svcAwacs, "dope", "Magic, Colt one one, bogey dope"}, {svcAwacs, "picture", "Colt one one, picture"}, {svcAwacs, "declare", "Colt one one, declare three two zero for thirty"},
		{svcAwacs, "home", "Colt one one, request vector to home plate"}, {svcAwacs, "tanker", "Colt one one, vector to tanker"}, {svcAwacs, "alpha", "Colt one one, alpha check"}, {svcAwacs, "checkin", "Magic, Colt one one, checking in"},
		{svcMarshal, "inbound", "Marshal, Colt one one, inbound for recovery"}, {svcMarshal, "see10", "Colt one one, see you at ten"}, {svcMarshal, "commence", "Colt one one, commencing"}, {svcMarshal, "established", "Colt one one, established in marshal"},
		{svcBoatApp, "platform", "Carrier Approach, Colt one one, platform"}, {svcBoat, "overhead", "Carrier Tower, Colt one one, overhead angels two"}, {svcBoat, "break", "Colt one one, initial"}, {svcBoat, "abeam", "Colt one one, abeam"}, {svcBoat, "ball", "Colt one one, hornet ball"}, {svcBoat, "bolter", "Colt one one, bolter"},
		{svcJtac, "checkin", "Warrior, Colt one one, checking in"}, {svcJtac, "nine", "Colt one one, ready for nine line"}, {svcJtac, "hot", "Colt one one, in hot"}, {svcJtac, "off", "Colt one one, off safe"}, {svcJtac, "tally", "Colt one one, tally target"},
		{svcRange, "enter", "Range Control, Colt one one, request range entry"}, {svcRange, "hot", "Colt one one, rolling in hot"}, {svcRange, "leave", "Colt one one, range work complete"},
		{svcAwacs, "alert", "Magic, Colt one one, on alert five"}, {svcAwacs, "parrot", "Colt one one, parrot check"}, {svcAwacs, "rtb", "Colt one one, returning to base"}, {svcAwacs, "ejected", "Colt one one, pilot down, good chute"}, {svcAwacs, "survivor", "Colt one one, vector to survivor"}, {svcAwacs, "bda", "Colt one one, in flight report"},
	} {
		n++
		for _, v := range []string{"anglais", "accent"} {
			a, sr := []float32(nil), 0
			if v == "anglais" {
				a, sr = en.Say(m[2], (i*71)%900, 1.1)
			} else {
				a, sr = fr.sayFrench(m[2], 0, 0, 1.05)
			}
			x := r.Transcribe(a, sr)
			if g := pickOrder(ordersOf(m[0]), plainText(x), 0.3); g == m[1] {
				ok[v]++
			} else {
				t.Logf("%s %q entendu %q -> %q", v, m[2], strings.TrimSpace(x), g)
			}
		}
	}
	t.Log(ok, "sur", n)
}
