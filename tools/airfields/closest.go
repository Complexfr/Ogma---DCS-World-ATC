package main

import "ogma/internal/domain/geo"

// closest is the beacon of a kind nearest to an airfield: v is its frequency or its channel,
// m its distance to the runways.
type closest struct {
	b beacon
	v string
	m float64
}

// copy writes the beacon in an airfield, as kind k.
func (x closest) copy(k string) func(*geo.Row) {
	return func(r *geo.Row) {
		if r.Nav == nil {
			r.Nav = map[string]string{}
		}
		r.Nav[k], r.Nav[k+"i"] = x.v, x.b.ident
	}
}
