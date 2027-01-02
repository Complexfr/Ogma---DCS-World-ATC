package voices

import (
	"slices"
	"strings"
	"time"

	"ogma/internal/domain/nlu"
)

// recording is a message that Ogma records itself, with its own keys. The other program may have recorded it
// too, if it came meanwhile: the message belongs to Ogma.
type recording struct {
	from, to time.Time // to is zero while the key is held
	text     string    // empty until it is transcribed
}

// holds tells whether a recording holds message h, transcribed as text by the other program.
func (r *recording) holds(h *bridgePress, text string) bool {
	if h.sent != nil {
		return r.during(h.sent)
	}
	return (r.to.IsZero() || r.to.After(h.since)) && (r.text == "" || alike(r.text, text))
}

// during tells whether a message was recorded while an SRS key was held.
func (r *recording) during(x *sending) bool {
	return (x.to.IsZero() || r.from.Before(x.to)) && (r.to.IsZero() || x.from.Before(r.to))
}

// alike tells whether two transcriptions may be those of the same message: they share most of the words of the
// shorter one.
func alike(a, b string) bool {
	x, y := strings.Fields(nlu.PlainText(a)), strings.Fields(nlu.PlainText(b))
	same := 0
	for _, w := range x {
		if slices.Contains(y, w) {
			same++
		}
	}
	return 2*same > min(len(x), len(y))
}
