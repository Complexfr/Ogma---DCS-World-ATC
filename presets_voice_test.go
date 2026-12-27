package main

import (
	"os"
	"strings"
	"testing"
)

// Les réponses à un changement de canal passent-elles la reconnaissance vocale ?
func TestPresetVoice(t *testing.T) {
	d := os.Getenv("OGMA_MODELS")
	if d == "" {
		t.Skip("modèles absents")
	}
	if err := loadSherpa(d + "/lib"); err != nil {
		t.Fatal(err)
	}
	en, err := newSynth(d+"/tts", 2)
	if err != nil {
		t.Fatal(err)
	}
	fr, err := newSynthFile("/tmp/m/vits-piper-fr_FR-tom-medium", "fr_FR-tom-medium.onnx", 2)
	if err != nil {
		t.Fatal(err)
	}
	rec, err := newRecognizer(d+"/stt", 4)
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
				a, sr = fr.sayFrench(s, 0, 0, 1.05)
			}
			x := strings.TrimSpace(rec.Transcribe(a, sr))
			good := false
			if c := strings.Contains(s, "niner"); c || strings.Contains(s, "one four") {
				good = saidChannel(x) == map[bool]int{true: 9, false: 14}[c]
			} else {
				r := presetRig(t)
				p := r.e.sidePilot(svcAwacs)
				p.Svc = svcAwacs
				r.e.boatOn(p, svcMarshal)
				var q Parsed
				good = r.e.presetTalk(p, normalize(x, "Colt 1-1", batumi, &q), x, "")
			}
			if good {
				ok[v]++
			} else {
				t.Logf("%s %q entendu %q", v, s, x)
			}
		}
	}
	t.Log(ok, "sur", n)
}
