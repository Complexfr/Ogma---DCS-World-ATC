package desk

import (
	"fmt"
	"time"
)

// pushed is the last frequency change requested.
type pushed struct {
	Name      string
	At        time.Time
	freq      string
	Mhz       float64 // frequency of the channel
	Radio, Ch int     // 0: given as a frequency
}

func (c *pushed) Channel() string {
	if c.Radio > 1 {
		return fmt.Sprintf("radio %d channel %d", c.Radio, c.Ch)
	}
	return fmt.Sprintf("channel %d", c.Ch)
}
