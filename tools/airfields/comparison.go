package main

import (
	"fmt"
	"math"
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
	lost   []string // towers of DCS that are at no airfield of Ogma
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

// ils is a localizer of DCS in front of its runway.
type ils struct {
	i   int // the airfield
	rwy string
	off float64 // metres from the axis
	b   beacon
}

// localizers compares the ILS. Their position also proves the runways: a localizer is on the axis.
func (c *comparison) localizers(l []beacon) {
	best := map[string]ils{} // airfield and runway -> its localizer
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
	}
	for _, x := range best {
		c.tuned(x)
	}
	for i, r := range c.rows {
		for rwy, f := range r.Ils {
			if _, ok := best[strconv.Itoa(i)+"|"+rwy]; r.Map == c.name && !ok {
				c.differ(i, "ils "+rwy, "DCS has none, Ogma "+f, nil)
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

func (c *comparison) tuned(x ils) {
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
	if x.b.hz < 108e6 || x.b.hz >= 112e6 {
		fix = nil
	}
	c.differ(x.i, "ils "+x.rwy, fmt.Sprintf("DCS has %s %s, Ogma %q", x.b.ident, x.b.mhz(), have), fix)
}

// stray is a localizer without a runway: a runway, or an airfield, is missing in Ogma.
func (c *comparison) stray(b beacon) {
	i, m := c.nearest(b)
	text := fmt.Sprintf("localizer %s %s at %.5f %.5f, landing heading %03.0f, without a runway", b.ident, b.mhz(), b.lat, b.lon, b.landing())
	if i >= 0 && m < 2500 {
		c.at[group(b.id)] = i
		c.differ(i, "runway "+b.ident, text, nil)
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

// beacons: the nearest of each kind beside a runway must be in Ogma, and those of Ogma must
// exist in DCS.
func (c *comparison) beacons(l []beacon) {
	near, here := map[string]closest{}, map[string]bool{}
	for _, b := range l {
		for k, v := range uses(b) {
			here[k+v+b.ident] = true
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
			if r.Map == c.name && v != "" && !here[k+v+ident] {
				c.differ(i, "nav "+k, fmt.Sprintf("no beacon %s %s in DCS", ident, v), nil)
			}
		}
	}
}

// towers compares the frequencies that DCS writes.
func (c *comparison) towers(l []tower) {
	for _, t := range l {
		i, ok := c.at[group(t.id)]
		if !ok {
			i = c.named(t)
		}
		if i < 0 {
			c.lost = append(c.lost, t.name)
			continue
		}
		r := c.rows[i]
		for band, have := range map[string]string{"vhf": r.Vhf, "uhf": r.Uhf, "fm": r.Fm} {
			if v := t.mhz[band]; v > 0 && !same(have, v) {
				c.differ(i, "tower "+band, fmt.Sprintf("DCS has %s %g, Ogma %q", t.name, v, have), nil)
			}
		}
	}
}

// named finds the airfield of a tower by its name, or by frequencies that only one has.
func (c *comparison) named(t tower) int {
	only, n := -1, 0
	agree := func(have, band string) bool { return t.mhz[band] == 0 || same(have, t.mhz[band]) }
	for i, r := range c.rows {
		if r.Map != c.name {
			continue
		}
		if letters(r.Name) == letters(t.name) {
			return i
		}
		if t.mhz["vhf"] > 0 && agree(r.Vhf, "vhf") && agree(r.Uhf, "uhf") && agree(r.Fm, "fm") {
			only, n = i, n+1
		}
	}
	if n != 1 {
		return -1
	}
	return only
}
