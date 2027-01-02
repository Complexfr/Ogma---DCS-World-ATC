package radio

import (
	"slices"
)

type controlState struct {
	n     int
	Asks  []*proposal
	delay int // seconds before Ogma speaks for you, 0: never
}

// forget drops the suggestions of an airfield the pilot has left.
func (c *controlState) forget() { c.Asks = slices.DeleteFunc(c.Asks, (*proposal).stale) }

func (c *controlState) drop(id int) {
	c.Asks = slices.DeleteFunc(c.Asks, func(k *proposal) bool { return k.Id == id })
}
