package main

import (
	"fmt"
	"strings"
	"text/tabwriter"

	"ogma/internal/domain/geo"
)

const scoreFile = "tools/airfields/score.txt"

// score counts what Ogma knows on each map. It is in the repository: the diff of a pull
// request shows what it improves, and what it breaks.
func score(d *data) string {
	var b strings.Builder
	b.WriteString(`# What Ogma knows about the airfields. Written by: go run ./tools/airfields score -write
#   charted    thresholds from a chart of DCS    other, rough: from elsewhere (mu 1, 2 in airfields.json)
#   guessed    tower frequencies not found in DCS (gu)        none: no frequency at all
#   ils, nav   runway directions with an ILS, airfields with a beacon
#   dcs, osm   taxiway charts surveyed in DCS, from OpenStreetMap
#   routes     runway directions with a detailed route from the parking / all of them
#   named      routes whose holding point has a name

`)
	w := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "map\tairfields\tcharted\tother\trough\tguessed\tnone\tils\tnav\tdcs\tosm\troutes\tnamed")
	total := tally{}
	for _, land := range geo.Lands {
		t := tally{}
		for i, r := range d.rows {
			if r.Map == land.Name {
				t.add(d, r, d.fields[i])
			}
		}
		fmt.Fprintf(w, "%s\t%s\n", land.Name, t)
		for i := range t {
			total[i] += t[i]
		}
	}
	fmt.Fprintf(w, "all\t%s\n", total)
	w.Flush()
	return b.String()
}
