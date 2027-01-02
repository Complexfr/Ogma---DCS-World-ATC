package voices

import (
	"time"

	"ogma/internal/config"
	"ogma/internal/domain/analysis"
)

// BridgeVoice is how the message was said.
type BridgeVoice struct {
	AtMs float64 `json:"atMs"` // from the press to the first word
	DurS float64 `json:"durS"` // from the first word to the last
	Gap  float64 `json:"gap"`  // share of silence inside
}

// measured gives the voice measurements in the form Ogma makes them, nil if they are missing or absurd.
func (x *BridgeVoice) measured(u *utterance) *analysis.VoiceMeta {
	most := config.Bridge.VoiceMax.Seconds()
	if x == nil || !(x.DurS > 0 && x.DurS <= most && x.AtMs >= 0 && x.AtMs <= most*1000 && x.Gap >= 0 && x.Gap <= 1) {
		return nil
	}
	return &analysis.VoiceMeta{At: u.from.Add(time.Duration(x.AtMs * float64(time.Millisecond))), Dur: x.DurS, Gap: x.Gap, Over: u.over}
}
