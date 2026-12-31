package voice

import (
	"os"
	"strings"
	"testing"

	"ogma/internal/domain/nlu"
	"ogma/internal/domain/station"
	"ogma/internal/testkit/simkit"
)

// Do requests to the AWACS and the carrier get through speech recognition?
func TestSideVoice(t *testing.T) {
	d := os.Getenv("OGMA_MODELS")
	if d == "" {
		t.Skip("models missing")
	}
	if err := LoadSherpa(d + "/lib"); err != nil {
		t.Fatal(err)
	}
	fr, err := NewSynthFile("/tmp/m/vits-piper-fr_FR-tom-medium", "fr_FR-tom-medium.onnx", 2)
	if err != nil {
		t.Fatal(err)
	}
	en, err := NewSynth(d+"/tts", 2)
	if err != nil {
		t.Fatal(err)
	}
	r, err := NewRecognizer(d+"/stt", 4)
	if err != nil {
		t.Fatal(err)
	}
	ok, n := map[string]int{}, 0
	for i, m := range [][3]string{
		{station.Awacs, "dope", "Magic, Colt one one, bogey dope"}, {station.Awacs, "picture", "Colt one one, picture"}, {station.Awacs, "declare", "Colt one one, declare three two zero for thirty"},
		{station.Awacs, "home", "Colt one one, request vector to home plate"}, {station.Awacs, "tanker", "Colt one one, vector to tanker"}, {station.Awacs, "alpha", "Colt one one, alpha check"}, {station.Awacs, "checkin", "Magic, Colt one one, checking in"},
		{station.Marshal, "inbound", "Marshal, Colt one one, inbound for recovery"}, {station.Marshal, "see10", "Colt one one, see you at ten"}, {station.Marshal, "commence", "Colt one one, commencing"}, {station.Marshal, "established", "Colt one one, established in marshal"},
		{station.BoatApp, "platform", "Carrier Approach, Colt one one, platform"}, {station.Boat, "overhead", "Carrier Tower, Colt one one, overhead angels two"}, {station.Boat, "break", "Colt one one, initial"}, {station.Boat, "abeam", "Colt one one, abeam"}, {station.Boat, "ball", "Colt one one, hornet ball"}, {station.Boat, "bolter", "Colt one one, bolter"},
		{station.Jtac, "checkin", "Warrior, Colt one one, checking in"}, {station.Jtac, "nine", "Colt one one, ready for nine line"}, {station.Jtac, "hot", "Colt one one, in hot"}, {station.Jtac, "off", "Colt one one, off safe"}, {station.Jtac, "tally", "Colt one one, tally target"},
		{station.Range, "enter", "Range Control, Colt one one, request range entry"}, {station.Range, "hot", "Colt one one, rolling in hot"}, {station.Range, "leave", "Colt one one, range work complete"},
		{station.Awacs, "alert", "Magic, Colt one one, on alert five"}, {station.Awacs, "parrot", "Colt one one, parrot check"}, {station.Awacs, "rtb", "Colt one one, returning to base"}, {station.Awacs, "ejected", "Colt one one, pilot down, good chute"}, {station.Awacs, "survivor", "Colt one one, vector to survivor"}, {station.Awacs, "bda", "Colt one one, in flight report"},
	} {
		n++
		for _, v := range []string{"anglais", "accent"} {
			a, sr := []float32(nil), 0
			if v == "anglais" {
				a, sr = en.Say(m[2], (i*71)%900, 1.1)
			} else {
				a, sr = simkit.SayFrench(fr.SayPhonemes, m[2], 0, 0, 1.05)
			}
			x := r.Transcribe(a, sr)
			if g := nlu.PickOrder(nlu.OrdersOf(m[0]), nlu.PlainText(x), 0.3); g == m[1] {
				ok[v]++
			} else {
				t.Logf("%s %q heard %q -> %q", v, m[2], strings.TrimSpace(x), g)
			}
		}
	}
	t.Log(ok, "of", n)
}
