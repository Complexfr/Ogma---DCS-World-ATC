package voice

import (
	"math/rand"
	"os"
	"slices"
	"strings"
	"testing"

	"ogma/internal/domain/atc"
	"ogma/internal/domain/french"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
	"ogma/internal/testkit"
)

// French voice read back by recognition: OGMA_FR=folder containing tts-fr and stt-fr.
func TestFrenchVoice(t *testing.T) {
	d := os.Getenv("OGMA_FR")
	if d == "" {
		t.Skip("OGMA_FR missing")
	}
	if err := LoadSherpa(d + "/lib"); err != nil {
		t.Fatal(err)
	}
	s, err := NewSynth(d+"/tts-fr", 2)
	if err != nil {
		t.Fatal(err)
	}
	r, err := NewRecognizer(d+"/stt-fr", 4)
	if err != nil {
		t.Fatal(err)
	}
	en, err := NewSynth(d+"/../set/tts", 2)
	if err != nil {
		t.Fatal(err)
	}
	rnd := rand.New(rand.NewSource(1))
	for _, f := range []string{"french.txt", "french-control.txt", "english.txt"} {
		b, _ := os.ReadFile(testkit.Path("testdata/") + f)
		n, good, wrong := 0, 0, 0
		for i, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
			c := strings.Split(l, "|")
			if l == "" || l[0] == '#' || len(c) != 5 {
				continue
			}
			var pcm []float32
			var rate int
			if f == "phrases.txt" {
				if i%3 > 0 {
					continue
				}
				pcm, rate = en.Say(phrase.Spoken(c[4]), i*37%900, 1.05)
			} else {
				pcm, rate = s.sayFr(c[4], i%6, 1)
			}
			pad := make([]float32, rate/3)
			a := append(append(append([]float32{}, pad...), pcm...), pad...)
			for j := range a {
				a[j] = a[j]*0.5 + float32(rnd.NormFloat64()*0.005)
			}
			heard := r.Transcribe(a, rate)
			e := atc.New(geo.Batumi)
			p := e.Pilot("own", "Colt 1-1")
			p.Phase = c[0]
			q := nlu.Parse(french.FromFrench(heard), "Colt 1-1", e.Prior(p), geo.Batumi)
			n++
			switch ok := slices.Contains(strings.Split(c[1], "/"), q.Intent); {
			case ok && q.Score >= 0.55:
				good++
			default:
				if q.Score >= 0.55 {
					wrong++
				}
				t.Logf("%s\n   -> %s\n   -> %s : %s %.2f", c[4], heard, french.FromFrench(heard), q.Intent, q.Score)
			}
		}
		t.Logf("%s: %d understood out of %d, including %d with the wrong meaning", f, good, n, wrong)
	}
}
