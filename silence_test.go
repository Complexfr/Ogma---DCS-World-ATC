package main

import (
	"math/rand"
	"os"
	"testing"
)

// Un appui à vide ne doit rien faire dire au modèle.
func TestSilence(t *testing.T) {
	d := os.Getenv("OGMA_MODELS")
	if d == "" {
		t.Skip("modèles absents")
	}
	if err := loadSherpa(d + "/lib"); err != nil {
		t.Fatal(err)
	}
	rnd := rand.New(rand.NewSource(1))
	r, err := newRecognizer(d+"/stt", 4)
	if err != nil {
		t.Fatal(err)
	}
	for _, sec := range []float64{0.4, 1, 3} {
		for _, g := range []float64{0, 0.001, 0.01, 0.05} {
			a := make([]float32, int(16000*sec))
			lo := 0.0
			for i := range a {
				lo = lo*0.95 + rnd.NormFloat64()*g
				a[i] = float32(lo)
			}
			if x := r.Transcribe(a, 16000); x != "" {
				t.Errorf("%.1f s, bruit %.3f : %q", sec, g, x)
			}
		}
	}
}
