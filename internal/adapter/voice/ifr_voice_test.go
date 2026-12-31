package voice

import (
	"os"
	"testing"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/testkit/simkit"
)

// Do instrument requests get through speech recognition?
func TestIFRVoice(t *testing.T) {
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
	for i, c := range []struct{ s, want string }{
		{"Batumi Ground, Colt one one, request I F R clearance to Kutaisi, flight level one six zero", "ifr"},
		{"Batumi Approach, Colt one one, request I L S approach runway one three", "ifr"},
		{"Colt one one, request radar approach", "ifr"},
		{"Colt one one, request precision approach", "ifr"},
		{"Colt one one, established on the localizer", "final"},
		{"Colt one one, request descent to five thousand feet", "level"},
		{"Colt one one, request holding", "holding"},
		{"Colt one one, going missed", "goaround"},
		{"Colt one one, cancel I F R", "cancelifr"},
		{"Colt one one, request flight following", "follow"},
	} {
		n++
		for _, v := range []string{"anglais", "accent"} {
			a, sr := []float32(nil), 0
			if v == "anglais" {
				a, sr = en.Say(c.s, (i*71)%900, 1.1)
			} else {
				a, sr = simkit.SayFrench(fr.SayPhonemes, c.s, 0, 0, 1.05)
			}
			x := r.Transcribe(a, sr)
			q := nlu.Parse(x, "Colt 1-1", nil, geo.Batumi)
			if q.Intent == c.want {
				ok[v]++
			} else {
				t.Logf("%s %q heard %q -> %s %.2f [%s]", v, c.s, x, q.Intent, q.Score, q.Norm)
			}
		}
	}
	t.Log(ok, "of", n)
}
