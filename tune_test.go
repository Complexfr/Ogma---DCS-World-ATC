package main

import (
	"math"
	"os"
	"testing"
)

func TestTunePrepare(t *testing.T) {
	x := make([]float32, 16000)
	for i := range x {
		x[i] = float32(0.01 * math.Sin(float64(i)/8))
	}
	if y := (Tune{}).prepare(x, 16000); &y[0] != &x[0] {
		t.Error("sans réglage, le son ne change pas")
	}
	y := Tune{Tempo: 0.9, Level: true}.prepare(x, 16000)
	if r := float64(len(y)) / 16000; math.Abs(r-1/0.9) > 0.01 {
		t.Error("vitesse :", r)
	}
	if z, rate := unwav(wav(x, 16000)); rate != 16000 || len(z) != len(x) || math.Abs(float64(z[9]-x[9])) > 1e-3 {
		t.Error("relecture :", rate, len(z))
	}
}

// Avec les modèles : une voix à fort accent français lit les phrases, le
// réglage choisi ne fait jamais moins bien que le réglage normal.
func TestTuneSearch(t *testing.T) {
	d := os.Getenv("OGMA_TUNE")
	if d == "" {
		t.Skip("OGMA_TUNE absent")
	}
	if err := loadSherpa(d + "/lib"); err != nil {
		t.Fatal(err)
	}
	for level := range 2 {
		s, err := newSynthFile("/tmp/m/vits-piper-fr_FR-upmc-medium", "fr_FR-upmc-medium.onnx", 4)
		if err != nil {
			t.Fatal(err)
		}
		var l []tuneCase
		for _, p := range calibPhrases {
			pcm, rate := s.sayFrench(p.shown("Batumi", "Colt 1-1"), 1, level, 1.15)
			pcm = resample(pcm, rate, micRate)
			for k := range pcm {
				pcm[k] *= 0.15
			}
			l = append(l, tuneCase{p, pcm, micRate})
		}
		e := newEngine(batumi)
		e.Pilot("own", "Colt 1-1")
		best, was, now, err := tuneSearch(l, "Colt 1-1", batumi, func(b float64) (*Recognizer, func(), error) {
			r, err := newTuned(d+"/stt", 4, float32(b))
			if err == nil {
				r.Expect(e.Words())
			}
			return r, func() { sh.destroyRec(r.h) }, err
		}, func(int, int) {})
		t.Logf("%+v : %d puis %d sur %d, %v", best, was, now, len(l), err)
		if err != nil || best != plainTune && now < was+2 {
			t.Fail()
		}
	}
}
