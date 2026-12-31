package voice

import (
	"os"
	"strings"
	"testing"

	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/station"
	"ogma/internal/testkit/simkit"
)

// Do replies to a channel change get through speech recognition?
func TestPresetVoice(t *testing.T) {
	d := os.Getenv("OGMA_MODELS")
	if d == "" {
		t.Skip("models missing")
	}
	if err := LoadSherpa(d + "/lib"); err != nil {
		t.Fatal(err)
	}
	en, err := NewSynth(d+"/tts", 2)
	if err != nil {
		t.Fatal(err)
	}
	fr, err := NewSynthFile("/tmp/m/vits-piper-fr_FR-tom-medium", "fr_FR-tom-medium.onnx", 2)
	if err != nil {
		t.Fatal(err)
	}
	rec, err := NewRecognizer(d+"/stt", 4)
	if err != nil {
		t.Fatal(err)
	}
	ok, n := map[string]int{}, 0
	for i, s := range []string{"Colt one one, wrong preset, say frequency", "Magic, Colt one one, wrong preset", "Say frequency, Colt one one", "Colt one one, negative preset", "Colt one one, channel is not good, say the frequency", "push channel niner, Colt one one", "channel one four, Colt one one"} {
		n++
		for _, v := range []string{"anglais", "accent"} {
			a, sr := []float32(nil), 0
			if v == "anglais" {
				a, sr = en.Say(s, (i*71)%900, 1.1)
			} else {
				a, sr = simkit.SayFrench(fr.SayPhonemes, s, 0, 0, 1.05)
			}
			x := strings.TrimSpace(rec.Transcribe(a, sr))
			good := false
			if c := strings.Contains(s, "niner"); c || strings.Contains(s, "one four") {
				good = desk.SaidChannel(x) == map[bool]int{true: 9, false: 14}[c]
			} else {
				r := simkit.PresetRig(t)
				p := r.E.SidePilot(station.Awacs)
				p.Svc = station.Awacs
				r.E.Carrier.BoatOn(p, station.Marshal)
				var q nlu.Parsed
				good = r.E.PresetTalk(p, nlu.Normalize(x, "Colt 1-1", geo.Batumi, &q), x, "")
			}
			if good {
				ok[v]++
			} else {
				t.Logf("%s %q heard %q", v, s, x)
			}
		}
	}
	t.Log(ok, "of", n)
}
