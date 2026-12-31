package app

import (
	"os"
	"testing"

	"ogma/internal/adapter/desktop"
	"ogma/internal/adapter/voice"
	"ogma/internal/domain/atc"
	"ogma/internal/domain/geo"
	"ogma/internal/testkit/simkit"
)

// With the models: a voice with a strong French accent reads the phrases, the
// chosen setting never does worse than the normal one.
func TestTuneSearch(t *testing.T) {
	d := os.Getenv("OGMA_TUNE")
	if d == "" {
		t.Skip("OGMA_TUNE not set")
	}
	if err := voice.LoadSherpa(d + "/lib"); err != nil {
		t.Fatal(err)
	}
	for level := range 2 {
		s, err := voice.NewSynthFile("/tmp/m/vits-piper-fr_FR-upmc-medium", "fr_FR-upmc-medium.onnx", 4)
		if err != nil {
			t.Fatal(err)
		}
		var l []tuneCase
		for _, p := range calibPhrases {
			pcm, rate := simkit.SayFrench(s.SayPhonemes, p.shown("Batumi", "Colt 1-1"), 1, level, 1.15)
			pcm = voice.Resample(pcm, rate, desktop.MicRate)
			for k := range pcm {
				pcm[k] *= 0.15
			}
			l = append(l, tuneCase{p, pcm, desktop.MicRate})
		}
		e := atc.New(geo.Batumi)
		e.Pilot("own", "Colt 1-1")
		best, was, now, err := tuneSearch(l, "Colt 1-1", geo.Batumi, func(b float64) (*voice.Recognizer, func(), error) {
			r, err := voice.NewTuned(d+"/stt", 4, float32(b))
			if err == nil {
				r.Expect(e.Words())
			}
			return r, r.Close, err
		}, func(int, int) {})
		t.Logf("%+v: %d then %d out of %d, %v", best, was, now, len(l), err)
		if err != nil || best != voice.PlainTune && now < was+2 {
			t.Fail()
		}
	}
}
