package desk

import (
	"fmt"
	"math"
	"time"

	"ogma/internal/domain/atc/model"
)

type Closure struct {
	Why    string
	Until  time.Time // zero: end unknown
	Manual bool
	Seen   time.Time // last observation, for an occupied runway
}

func (c *Closure) Text(e *State, rwy string) string {
	s := "runway " + rwy + " closed, " + c.Why + " on the runway"
	if c.Why == model.ShutWork {
		s = "runway " + rwy + " closed for repairs"
	}
	if !c.Until.IsZero() {
		if m := int(math.Ceil(c.Until.Sub(e.Now()).Minutes()/5)) * 5; m > 0 {
			return s + fmt.Sprintf(", expect %d minutes", m)
		}
	}
	return s + ", duration unknown"
}
