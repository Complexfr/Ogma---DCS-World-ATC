package app

import (
	"ogma/internal/adapter/desktop"
	"ogma/internal/adapter/voice"
	"ogma/internal/app/core"
)

var (
	_ core.Recogniser = (*voice.Recognizer)(nil)
	_ core.Speaker    = (*voice.Synth)(nil)
	_ core.Microphone = (*desktop.Mic)(nil)
)
