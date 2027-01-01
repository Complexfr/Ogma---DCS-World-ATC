package main

import (
	"fmt"
	"strings"
)

// tower is an entry of Radio.lua: its bands are often missing, and then DCS picks them itself.
type tower struct {
	id, name string
	mhz      map[string]float64 // "vhf", "uhf", "fm"
}

// tuned writes its frequencies, "" if DCS gives none.
func (t tower) tuned() string {
	var l []string
	for _, band := range []string{"vhf", "uhf", "fm"} {
		if v := t.mhz[band]; v > 0 {
			l = append(l, fmt.Sprintf("%g", v))
		}
	}
	return strings.Join(l, "/")
}
