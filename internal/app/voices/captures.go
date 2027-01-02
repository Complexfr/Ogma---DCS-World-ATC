package voices

import (
	"time"

	"ogma/internal/config"
)

// captures are the last sentences that Ogma has recorded itself, with its own microphone. Each one belongs to it,
// even if another program has come meanwhile (docs/adr/0014).
type captures struct{ l []*capture }

type capture struct{ from, to time.Time } // to is zero while the key is held

// open notes that the microphone opens.
func (c *captures) open(now time.Time) *capture {
	x := &capture{from: now}
	c.l = append(c.l[max(0, len(c.l)-config.Bridge.Kept+1):], x)
	return x
}

// during tells whether Ogma was recording at some time between from and to: the pilot has one voice.
func (c *captures) during(from, to time.Time) bool {
	for _, x := range c.l {
		if x.from.Before(to) && (x.to.IsZero() || x.to.After(from)) {
			return true
		}
	}
	return false
}
