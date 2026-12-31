package app

import (
	"ogma/internal/adapter/desktop"
	"ogma/internal/adapter/voice"
)

// What the program asks of the voice and of the microphone. The packages voice and
// desktop provide it; a test may provide something else.
type (
	recogniser interface {
		Expect(words []string)                     // words to favour
		Expected() string                          // the same, as given to the model
		Transcribe(pcm []float32, rate int) string // with the tuning to the player's voice
		Raw(pcm []float32, rate int) string        // without it, for the other players
		Retire()                                   // frees it once nobody uses it any more
	}
	speaker interface {
		Speak(text string, voice int, speed float32) (pcm []float32, rate int)
		HasFrench() bool
		AddFrench(*voice.Synth)
	}
	microphone interface {
		Start()
		Stop() []float32
		Level() float64
		Close()
	}
)

var (
	_ recogniser = (*voice.Recognizer)(nil)
	_ speaker    = (*voice.Synth)(nil)
	_ microphone = (*desktop.Mic)(nil)
)
