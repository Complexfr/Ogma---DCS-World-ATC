package voice

import (
	"os"
	"strings"
	"testing"
	"time"

	"ogma/internal/adapter/desktop"
	"ogma/internal/domain/phrase"
)

// Full loop on Windows: voice, audio output, microphone, recognition. Needs an
// audio output looped back to the input.
func TestWindowsAudio(t *testing.T) {
	d := os.Getenv("OGMA_WIN")
	if d == "" {
		t.Skip()
	}
	in, out := desktop.AudioDevices()
	t.Log(in, out, desktop.KeyName(desktop.PTT{Key: 0x13}), desktop.KeyName(desktop.PTT{Key: 0xA3}), desktop.KeyName(desktop.PTT{Key: 0x91}))
	if err := LoadSherpa(Packs["lib"].Path(d)); err != nil {
		t.Fatal(err)
	}
	s, err := NewSynth(Packs["tts"].Path(d), 2)
	if err != nil {
		t.Fatal(err)
	}
	r, err := NewRecognizer(Packs["leger"].Path(d), 2)
	if err != nil {
		t.Fatal(err)
	}
	m, err := desktop.OpenMic("")
	if err != nil {
		t.Fatal(err)
	}
	for _, fx := range []bool{false, true} {
		time.Sleep(600 * time.Millisecond)
		x, rate := s.Say(phrase.Spoken("Colt 1-1, runway 31, cleared for takeoff."), 10, 1.1)
		m.Start()
		t0 := time.Now()
		if err := desktop.PlayPCM("", desktop.Radio(x, rate, 0.8, fx), rate, func() bool { return false }); err != nil {
			t.Fatal(err)
		}
		el := time.Since(t0)
		time.Sleep(400 * time.Millisecond)
		pcm := m.Stop()
		g := r.Transcribe(pcm, desktop.MicRate)
		t.Logf("radio=%v duration %.1fs, playback %v, captured %.1fs: %q", fx, float64(len(x))/float64(rate), el.Round(10*time.Millisecond), float64(len(pcm))/desktop.MicRate, g)
		if !strings.Contains(strings.ToLower(g), "takeoff") && !strings.Contains(strings.ToLower(g), "take off") {
			t.Error("phrase not recognised")
		}
	}
	m.Close()
}
