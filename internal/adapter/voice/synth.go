package voice

import (
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"

	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
)

// Synth is the synthetic voice.
type Synth struct {
	h  uintptr
	fr atomic.Pointer[Synth] // French voice, if loaded
	mu sync.Mutex
}

// HasFrench tells whether the French voice is loaded.
func (s *Synth) HasFrench() bool { return s.fr.Load() != nil }

// AddFrench gives the French voice.
func (s *Synth) AddFrench(fr *Synth) { s.fr.Store(fr) }

// Speak says a displayed message; a negative voice is French.
func (s *Synth) Speak(text string, voice int, speed float32) ([]float32, int) {
	if fr := s.fr.Load(); voice < 0 && fr != nil {
		return fr.sayFr(text, -voice-1, speed)
	}
	return s.Say(phrase.Spoken(text), max(voice, 0), speed)
}

func (s *Synth) Say(text string, voice int, speed float32) ([]float32, int) {
	var cps, lens []int32
	for _, sen := range nlu.Phonemize(text) {
		cps = append(cps, sen...)
		lens = append(lens, int32(len(sen)))
	}
	return s.SayPhonemes(cps, lens, voice, speed)
}

func (s *Synth) SayPhonemes(cps, lens []int32, voice int, speed float32) ([]float32, int) {
	if len(cps) == 0 {
		return nil, 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	g := &cGenConfig{silence: 0.25, speed: speed, sid: int32(voice), codepoints: &cps[0], lens: &lens[0], sentences: int32(len(lens))}
	a := sh.generate(s.h, cs(""), g, 0, 0)
	runtime.KeepAlive(g)
	if a == nil {
		return nil, 0
	}
	defer sh.destroyAudio(a)
	if a.n <= 0 {
		return nil, 0
	}
	return append([]float32(nil), unsafe.Slice(a.samples, a.n)...), int(a.rate)
}
