package main

import (
	"fmt"

	"ogma/internal/domain/geo"
)

// tally has the columns of score.txt; the last two are routes wanted and routes named.
type tally [13]int

func (t *tally) add(d *data, r geo.Row, f *geo.Airfield) {
	count := func(i int, yes bool) {
		if yes {
			t[i]++
		}
	}
	t[0]++
	t[1+r.Rough]++
	count(4, r.Guessed == 1)
	count(5, r.Vhf == "" && r.Uhf == "")
	t[6] += len(r.Ils)
	count(7, len(r.Nav) > 0)
	_, file := d.chart(r.Map + "|" + r.Name)
	count(8, file == dcsFile)
	count(9, file == osmFile)
	for _, s := range f.Strips {
		for _, rwy := range []string{s.RwyA, s.RwyB} {
			x := s.Route(s.Parking, rwy)
			count(10, x != nil)
			count(11, true)
			count(12, x != nil && x.Hold != "")
		}
	}
}

func (t tally) String() string {
	s := ""
	for _, n := range t[:10] {
		s += fmt.Sprintf("%d\t", n)
	}
	return s + fmt.Sprintf("%d/%d\t%d", t[10], t[11], t[12])
}
