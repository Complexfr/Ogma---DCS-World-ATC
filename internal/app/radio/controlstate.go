package radio

import (
	"slices"
)

type controlState struct {
	n     int
	Asks  []*proposal
	delay int // seconds before Ogma speaks for you, 0: never
}

func (c *controlState) drop(id int) {
	c.Asks = slices.DeleteFunc(c.Asks, func(k *proposal) bool { return k.Id == id })
}
