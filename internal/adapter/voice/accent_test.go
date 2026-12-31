package voice

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ogma/internal/domain/atc"
	"ogma/internal/domain/geo"
	"ogma/internal/testkit"
	"ogma/internal/testkit/simkit"
)

func TestAccentTranscribe(t *testing.T) {
	d, out := os.Getenv("OGMA_MODELS"), os.Getenv("OGMA_BENCH")
	if d == "" || out == "" {
		t.Skip("models missing")
	}
	if err := LoadSherpa(d + "/lib"); err != nil {
		t.Fatal(err)
	}
	cases := testkit.LoadCases(t)
	type clip struct {
		pcm  []float32
		rate int
		i    int
		v    string
	}
	var clips []clip
	rnd := rand.New(rand.NewSource(7))
	voices := []struct {
		dir, file  string
		sid, level int
	}{{"vits-piper-fr_FR-upmc-medium", "fr_FR-upmc-medium.onnx", 1, 0}, {"vits-piper-fr_FR-tom-medium", "fr_FR-tom-medium.onnx", 0, 0}, {"vits-piper-fr_FR-upmc-medium", "fr_FR-upmc-medium.onnx", 1, 1}, {"vits-piper-fr_FR-gilles-low", "fr_FR-gilles-low.onnx", 0, 0}}
	for _, v := range voices {
		s, err := NewSynthFile(filepath.Join("/tmp/m", v.dir), v.file, 2)
		if err != nil {
			t.Fatal(err)
		}
		for i, c := range cases {
			a, sr := simkit.SayFrench(s.SayPhonemes, c.Text, v.sid, v.level, 1.05)
			for j := range a {
				a[j] = a[j]*0.5 + float32(rnd.NormFloat64()*0.006)
			}
			clips = append(clips, clip{a, sr, i, v.file[6:9] + string(rune('0'+v.level))})
		}
	}
	e := atc.New(geo.FieldNamed("Caucase", "Batumi"))
	e.Pilot("own", "Colt 1-1")
	var res []testkit.HeardCase
	pad := func(a []float32, rate int, sec, gain float64) []float32 {
		n := int(sec * float64(rate))
		o := make([]float32, len(a)+2*n)
		for i := range o {
			o[i] = float32(rnd.NormFloat64() * 0.0005)
		}
		pk := 0.0
		for _, v := range a {
			pk = max(pk, float64(v), -float64(v))
		}
		k := 1.0
		if gain > 0 && pk > 0 {
			k = gain / pk
		}
		for i, v := range a {
			o[n+i] += v * float32(k)
		}
		return o
	}
	for _, m := range strings.Split(os.Getenv("OGMA_STTS"), ",") {
		for _, v := range strings.Split(os.Getenv("OGMA_VAR"), ",") {
			var dec string
			var sec, gain float64
			var hot int
			fmt.Sscanf(strings.ReplaceAll(v, ":", " "), "%s %f %f %d", &dec, &sec, &gain, &hot)
			benchDecoding = map[string]string{"b": "modified_beam_search", "g": "greedy_search"}[dec]
			BenchBlank = float32(hot % 100)
			hot /= 100
			r, err := NewRecognizer(m, 4)
			if err != nil {
				t.Fatal(m, err)
			}
			if hot > 0 {
				r.Expect(e.Words())
			}
			t0 := time.Now()
			empty := 0
			for _, c := range clips {
				x := r.Transcribe(pad(c.pcm, c.rate, sec, gain), c.rate)
				if x == "" {
					empty++
				}
				res = append(res, testkit.HeardCase{Case: c.i, Voice: c.v, STT: filepath.Base(m) + " " + v, Heard: x})
			}
			t.Log(m, v, "empty", empty, "of", len(clips), time.Since(t0))
			r.Close()
		}
	}
	b, _ := json.MarshalIndent(res, "", " ")
	os.WriteFile(out, b, 0o644)
}
