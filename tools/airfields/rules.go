package main

import (
	"bytes"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"ogma/internal/domain/geo"
)

// rules lists what is wrong in the data, without DCS. The tests of internal/domain/geo add the
// heading and the length of the runways, the altitudes, the relief and the countries.
func rules(d *data) (l []finding) {
	if !bytes.Equal(d.text, d.formatted()) {
		l = append(l, finding{"*|*", "format", "run format"})
	}
	for i, r := range d.rows {
		add := func(rule, text string, args ...any) {
			l = append(l, finding{r.Map + "|" + r.Name, rule, fmt.Sprintf(text, args...)})
		}
		placed(d, i, add)
		runways(r, add)
		radios(r, add)
		around(r, d.fields[i], add)
	}
	return append(l, charted(d)...)
}

type adder func(rule, text string, args ...any)

// placed: the order of the file, and airfields given twice.
func placed(d *data, i int, add adder) {
	r := d.rows[i]
	if geo.LandOf(r.Map).Dcs == "" {
		add("map", "not a map of theatres.ini")
	}
	if i > 0 && d.rows[i-1].Map == r.Map && d.rows[i-1].Name >= r.Name {
		add("order", "should come before %s", d.rows[i-1].Name)
	}
	for k, o := range d.rows[:i] {
		if o.Map != r.Map {
			continue
		}
		if d.rows[i-1].Map != r.Map {
			add("order", "the airfields of a map follow one another")
			return
		}
		if f := d.fields[k]; f.Local(r.A[0], r.A[1]).Sub(geo.Vec{}).Len() < 2000 {
			add("twin", "%.0f m from %s", f.Local(r.A[0], r.A[1]).Len(), o.Name)
		}
	}
}

// strips gives the two names of each runway.
func strips(r geo.Row) (l [][2]string) {
	l = [][2]string{{r.Runways[0], r.Runways[1]}}
	for _, s := range r.Strips {
		l = append(l, [2]string{s[4].(string), s[5].(string)})
	}
	return l
}

func number(rwy string) int {
	n, _ := strconv.Atoi(strings.TrimRight(rwy, "LRC"))
	return n
}

func runways(r geo.Row, add adder) {
	var names []string
	for _, s := range strips(r) {
		if n := number(s[0]) - number(s[1]); n != 18 && n != -18 {
			add("opposite "+s[0], "%s is not opposite to %s", s[1], s[0])
		}
		for _, n := range s {
			if slices.Contains(names, n) {
				add("runway "+n, "two runways with this name")
			}
			names = append(names, n)
		}
	}
	for rwy, f := range r.Ils {
		if !slices.Contains(names, rwy) {
			add("ils "+rwy, "no such runway")
		}
		if v, err := strconv.ParseFloat(f, 64); err != nil || v < 108.1 || v > 111.96 || int(math.Round(v*100))/10%2 == 0 {
			add("ils "+rwy, "%s is not a localizer frequency", f)
		}
	}
}

var (
	reTacan = regexp.MustCompile(`^([1-9]|[1-9]\d|1[01]\d|12[0-6])[XY]$`)
	bands   = map[string][2]float64{"vhf": {108, 156}, "uhf": {225, 400}, "fm": {30, 88}, "v": {108, 118}, "n": {190, 1750}}
)

// inside tells whether a frequency written in the data is in its band.
func inside(s, band string) bool {
	v, err := strconv.ParseFloat(s, 64)
	return err == nil && !strings.HasSuffix(s, ".") && v >= bands[band][0] && v <= bands[band][1]
}

func radios(r geo.Row, add adder) {
	for band, s := range map[string]string{"vhf": r.Vhf, "uhf": r.Uhf, "fm": r.Fm} {
		if s != "" && !inside(s, band) {
			add(band, "%s is outside the band", s)
		}
		if v, _ := strconv.ParseFloat(s, 64); v == 121.5 || v == 243 {
			add(band, "%s is a distress frequency: Ogma moves the tower", s)
		}
	}
	for k, v := range r.Nav {
		switch k {
		case "t":
			if !reTacan.MatchString(v) {
				add("nav t", "%q is not a TACAN channel", v)
			}
		case "v", "n":
			if !inside(v, k) {
				add("nav "+k, "%q is outside the band", v)
			}
		case "ti", "vi", "ni":
			if r.Nav[k[:1]] == "" {
				add("nav "+k, "an identifier without a frequency")
			}
		default:
			add("nav "+k, "unknown beacon")
		}
	}
}

// around: what is near the runways must be neither on them nor far away.
func around(r geo.Row, f *geo.Airfield, add adder) {
	if len(r.Parking) == 2 {
		if m := axis(f, f.Parking); m < 30 || m > 3000 {
			add("parking", "%.0f m from the runways", m)
		}
	}
	for _, p := range f.Points {
		if nm := p.Pos.Sub(f.Center()).Len() / geo.Nm; nm < 1 || nm > 30 {
			add("point "+p.Key, "%.1f nm from the airfield", nm)
		}
	}
}

// axis is the distance from a position to the nearest runway.
func axis(f *geo.Airfield, p geo.Vec) float64 {
	best := math.Inf(1)
	for _, s := range f.Strips {
		_, m := geo.Project(geo.Vec{}, geo.DirVec(s.Course).Mul(s.Length), s.Local(f.Geo(p)))
		best = min(best, m)
	}
	return best
}

func charted(d *data) (l []finding) {
	seen := map[string]bool{}
	for k, c := range append(slices.Clone(d.dcs), d.osm...) {
		key := c.Map + "|" + c.Name
		why := broken(d, c)
		if why == "" && seen[key] {
			why = "two charts"
		}
		seen[key] = true
		if why != "" {
			l = append(l, finding{key, "chart", why})
			continue
		}
		if k >= len(d.dcs) {
			continue // without a route, the clearance names the runway only: counted in score.txt
		}
		for _, s := range d.fields[d.index(key)].Strips {
			for _, rwy := range []string{s.RwyA, s.RwyB} {
				if s.Route(s.Parking, rwy) == nil {
					l = append(l, finding{key, "route " + rwy, "no route from the parking"})
				}
			}
		}
	}
	return l
}

// broken tells why Ogma could not use a chart, or would use it in the wrong place.
func broken(d *data, c *geo.Chart) string {
	i := d.index(c.Map + "|" + c.Name)
	if i < 0 {
		return "no airfield " + c.Map + "|" + c.Name
	}
	if m := d.fields[i].Local(c.Origin[0], c.Origin[1]).Len(); m > 6000 {
		return fmt.Sprintf("the origin is %.0f m from the runway", m)
	}
	if len(c.Nodes)%2 != 0 || len(c.Edges)%3 != 0 || len(c.Names) == 0 || c.Names[0] != "" {
		return "p goes by two, e by three, and the first name is empty"
	}
	for k, n := range c.Edges {
		if most := []int{len(c.Nodes) / 2, len(c.Nodes) / 2, len(c.Names)}[k%3]; n < 0 || n >= most {
			return fmt.Sprintf("segment %d does not exist", k/3)
		}
	}
	for _, h := range c.Holds {
		if _, ok := h[0].(string); !ok || !isNumber(h[1]) || !isNumber(h[2]) {
			return fmt.Sprintf("holding point %v", h)
		}
	}
	return ""
}

func isNumber(x any) bool {
	_, ok := x.(float64)
	return ok
}
