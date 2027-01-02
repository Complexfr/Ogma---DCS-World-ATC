package voices

import "time"

// bridgePress is a message of the other program, from the press of its radio key.
type bridgePress struct {
	way
	id    string
	told  bool       // the other program announced the press
	at    time.Time  // the pilot began to speak, as far as Ogma knows
	since time.Time  // the message was said after that
	sent  *sending   // the SRS key it was sent with, nil if none was seen
	over  bool       // the pilot speaks over a controller
	holds bool       // the frequency is taken
	rec   *recording // Ogma records this message itself: its key was down before the other program came
}

// tie notes the SRS key a message was sent with. The press may have been announced late: the key tells when
// the pilot began, and on which radio.
func (h *bridgePress) tie(x *sending) {
	if x == nil {
		return
	}
	h.sent, h.way, h.since = x, x.way, x.from
	if x.from.Before(h.at) || !h.told {
		h.at = x.from
	}
}
