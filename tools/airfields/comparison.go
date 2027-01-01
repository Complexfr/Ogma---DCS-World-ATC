package main

import (
	"fmt"
	"math"
	"slices"
	"strconv"

	"ogma/internal/domain/geo"
)

// comparison goes through an installed map.
type comparison struct {
	*data
	name   string // the map, in Ogma
	known  accepted
	write  bool
	at     map[string]int // "airfield22" in DCS -> index of the airfield
	found  []finding
	copied int
	lost   []string // towers of DCS that are at no airfield of Ogma, and have no frequency
}

// differ notes a difference, or copies the value of DCS if it can and nobody decided otherwise.
func (c *comparison) differ(i int, rule, text string, fix func(*geo.Row)) {
	f := finding{c.name + "|" + c.rows[i].Name, "dcs " + rule, text}
	if c.write && fix != nil && c.known[f.key()] == "" {
		fix(&c.rows[i])
		c.copied++
		return
	}
	c.found = append(c.found, f)
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}

// ils is a localizer of DCS in front of its runway.
type ils struct {
	i   int // the airfield
	rwy string
	off float64 // metres from the axis
	b   beacon
}

// localizers compares the ILS. Their position also proves the runways: a localizer is on the axis.
func (c *comparison) localizers(l []beacon) {
	best, all := map[string]ils{}, map[string][]ils{} // airfield and runway -> its localizer
	for _, b := range l {
		if b.kind != "ILS_LOCALIZER" {
			continue
		}
		x := c.served(b)
		if x.off > 70 {
			c.stray(b)
			continue
		}
		c.at[group(b.id)] = x.i
		key := strconv.Itoa(x.i) + "|" + x.rwy
		if old, ok := best[key]; !ok || x.off < old.off {
			best[key] = x
		}
		all[key] = append(all[key], x)
	}
	for key, x := range best {
		sure := true
		for _, o := range all[key] {
			if o.b.hz != x.b.hz {
				sure = false
				c.differ(x.i, "ils "+x.rwy+" or "+o.b.mhz(), fmt.Sprintf("DCS has two localizers: %s %s and %s %s", x.b.ident, x.b.mhz(), o.b.ident, o.b.mhz()), nil)
			}
		}
		c.tuned(x, sure)
	}
	for i, r := range c.rows {
		for rwy, f := range r.Ils {
			if _, ok := best[strconv.Itoa(i)+"|"+rwy]; r.Map == c.name && !ok {
				c.differ(i, "ils "+rwy+" none, "+f, "DCS has none, Ogma "+f, nil)
			}
		}
	}
}

// served finds the runway direction whose axis is the nearest to a localizer.
func (c *comparison) served(b beacon) ils {
	x := ils{off: math.Inf(1), b: b}
	for i, r := range c.rows {
		if r.Map != c.name {
			continue
		}
		for _, s := range c.fields[i].Strips {
			for _, rwy := range []string{s.RwyA, s.RwyB} {
				if off, ok := beside(s, rwy, b); ok && off < x.off {
					x.i, x.rwy, x.off = i, rwy, off
				}
			}
		}
	}
	return x
}

// tuned compares the frequency; sure if no other localizer could be the right one.
func (c *comparison) tuned(x ils, sure bool) {
	if x.off > 40 {
		c.differ(x.i, "axis "+x.rwy, fmt.Sprintf("the localizer %s is %.0f m from the axis: are the thresholds right?", x.b.ident, x.off), nil)
	}
	have := c.rows[x.i].Ils[x.rwy]
	if same(have, x.b.hz/1e6) {
		return
	}
	fix := func(r *geo.Row) {
		if r.Ils == nil {
			r.Ils = map[string]string{}
		}
		r.Ils[x.rwy] = x.b.mhz()
	}
	if !sure || !localizer(x.b.mhz()) {
		fix = nil
	}
	c.differ(x.i, "ils "+x.rwy+" "+x.b.mhz()+", "+orNone(have), fmt.Sprintf("DCS has %s %s, Ogma %q", x.b.ident, x.b.mhz(), have), fix)
}

// stray is a localizer without a runway: a runway, or an airfield, is missing in Ogma.
func (c *comparison) stray(b beacon) {
	i, m := c.nearest(b)
	text := fmt.Sprintf("localizer %s %s at %.5f %.5f, landing heading %03.0f, without a runway", b.ident, b.mhz(), b.lat, b.lon, b.landing())
	if i >= 0 && m < 2500 {
		c.at[group(b.id)] = i
		c.differ(i, fmt.Sprintf("runway %s %s at %.3f %.3f", b.ident, b.mhz(), b.lat, b.lon), text, nil)
		return
	}
	c.found = append(c.found, finding{c.name + "|*", "dcs airfield " + b.ident + " " + b.mhz(), text})
}

// nearest gives the airfield of the map nearest to a beacon, and the distance to its runways.
func (c *comparison) nearest(b beacon) (at int, best float64) {
	at, best = -1, math.Inf(1)
	for i, r := range c.rows {
		if f := c.fields[i]; r.Map == c.name && math.Abs(f.Lat-b.lat) < 0.5 && math.Abs(f.Lon-b.lon) < 0.5 {
			if m := axis(f, f.Local(b.lat, b.lon)); m < best {
				at, best = i, m
			}
		}
	}
	return at, best
}

// uses: what a beacon gives, by the key of airfields.json.
func uses(b beacon) map[string]string {
	switch b.kind {
	case "TACAN":
		return map[string]string{"t": b.channel}
	case "VORTAC":
		return map[string]string{"t": b.channel, "v": b.mhz()}
	case "VOR", "VOR_DME":
		return map[string]string{"v": b.mhz()}
	case "HOMER", "AIRPORT_HOMER", "AIRPORT_HOMER_WITH_MARKER":
		return map[string]string{"n": strconv.FormatFloat(b.hz/1e3, 'f', -1, 64)}
	}
	return nil
}

// gives tells whether a beacon is the one of airfields.json: "116.90" is 116.9.
func gives(b beacon, k, v, ident string) bool {
	have := uses(b)[k]
	if have == "" || b.ident != ident {
		return false
	}
	n, err := strconv.ParseFloat(have, 64)
	return v == have || err == nil && same(v, n)
}

// Farther than this from the runways, in metres, a beacon is not that of the airfield.
const beaconOff = 10000.0

// beacons: the nearest of each kind beside a runway must be in Ogma, and those of Ogma must
// exist in DCS, near the airfield.
func (c *comparison) beacons(l []beacon) {
	near := map[string]closest{}
	for _, b := range l {
		for k, v := range uses(b) {
			i, m := c.nearest(b)
			key := strconv.Itoa(i) + k
			if old, ok := near[key]; k != "n" && v != "" && m < 3000 && (!ok || m < old.m) {
				near[key] = closest{b, v, m}
			}
		}
	}
	for i, r := range c.rows {
		for _, k := range []string{"t", "v", "n"} {
			v, ident := r.Nav[k], r.Nav[k+"i"]
			if x, ok := near[strconv.Itoa(i)+k]; v == "" && ok {
				c.differ(i, "nav "+k, fmt.Sprintf("DCS has %s %s, %.0f m from the runways, Ogma nothing", x.b.ident, x.v, x.m), x.copy(k))
			}
			if r.Map != c.name || v == "" {
				continue
			}
			if !heard(l, c.fields[i], k, v, ident) {
				c.differ(i, "nav "+k+" "+v, fmt.Sprintf("no beacon %s %s near it in DCS", ident, v), nil)
			}
		}
	}
}

// heard tells whether a beacon of airfields.json is near its airfield in DCS.
func heard(l []beacon, f *geo.Airfield, k, v, ident string) bool {
	return slices.ContainsFunc(l, func(b beacon) bool { return gives(b, k, v, ident) && axis(f, f.Local(b.lat, b.lon)) < beaconOff })
}

// towers compares the frequencies that DCS writes.
func (c *comparison) towers(l []tower) {
	for _, t := range l {
		i, ok := c.at[group(t.id)]
		if !ok {
			i = c.named(t)
		}
		if i < 0 {
			if s := t.tuned(); s != "" {
				c.found = append(c.found, finding{c.name + "|*", "dcs tower " + t.name + " " + s, "at no airfield of Ogma"})
			} else {
				c.lost = append(c.lost, t.name)
			}
			continue
		}
		r := c.rows[i]
		for band, have := range map[string]string{"vhf": r.Vhf, "uhf": r.Uhf, "fm": r.Fm} {
			if v := t.mhz[band]; v > 0 && !same(have, v) {
				c.differ(i, fmt.Sprintf("tower %s %g, %s", band, v, orNone(have)), fmt.Sprintf("DCS has %s %g, Ogma %q", t.name, v, have), nil)
			}
		}
	}
}

// named finds the airfield of a tower by its name. Never by its frequency: two towers exchanged
// would each prove the other.
func (c *comparison) named(t tower) int {
	name := letters(t.name)
	if n := codes[c.name+"|"+t.name]; n != "" {
		name = letters(n)
	}
	return slices.IndexFunc(c.rows, func(r geo.Row) bool { return r.Map == c.name && letters(r.Name) == name })
}
