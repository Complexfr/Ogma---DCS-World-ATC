package voice

import (
	"os"
	"testing"

	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/station"
	"ogma/internal/testkit/simkit"
)

// Do the new requests get through speech recognition?
func TestRegimeVoice(t *testing.T) {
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
	rec, err := NewRecognizer(d+"/stt", 4)
	if err != nil {
		t.Fatal(err)
	}
	ok, n := map[string]int{}, 0
	for i, c := range []struct{ s, want, reg string }{
		{"Tbilisi Radar, Colt one one, request V F R", "", ""},
		{"Colt one one, request military control", "regime", station.CAM},
		{"Colt one one, request switch to civil control", "regime", station.CAG},
		{"Georgia Military, Colt one one, request tactical", "regime", station.CAM},
		{"Colt one one, request civil I F R to Kutaisi", "regime", station.CAG},
		{"Colt one one, operations complete", "opsdone", ""},
		{"Colt one one, squawking four five two one", "squawking", ""},
		{"Colt one one, squawk ident", "squawking", ""},
		{"Colt one one, request operational air traffic V F R", "regime", station.CAM},
		{"Colt one one, request general air traffic I F R", "regime", station.CAG},
	} {
		n++
		for _, v := range []string{"anglais", "accent"} {
			a, sr := []float32(nil), 0
			if v == "anglais" {
				a, sr = en.Say(c.s, (i*71)%900, 1.1)
			} else {
				a, sr = simkit.SayFrench(fr.SayPhonemes, c.s, 0, 0, 1.05)
			}
			x := rec.Transcribe(a, sr)
			q := nlu.Parse(x, "Colt 1-1", nil, geo.Batumi)
			reg, _ := model.RegimeOf(q.Norm)
			if (c.want == "" && q.Svc == station.Civil) || c.want != "" && q.Intent == c.want && (c.reg == "" || reg == c.reg) {
				ok[v]++
			} else {
				t.Logf("%s %q heard %q -> %s %s %.2f [%s]", v, c.s, x, q.Intent, reg, q.Score, q.Norm)
			}
		}
	}
	t.Log(ok, "of", n)
}
