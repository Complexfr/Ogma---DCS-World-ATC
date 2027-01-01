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
// altitudes, the relief and the countries.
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

// strip is a runway of airfields.json: its two thresholds and its two names.
type strip struct {
	stretch
	names [2]string
}

func strips(r geo.Row) (l []strip) {
	l = []strip{{stretch{a: r.A, b: r.B}, [2]string{r.Runways[0], r.Runways[1]}}}
	for _, s := range r.Strips {
		at := func(i int) [2]float64 { return [2]float64{s[i].(float64), s[i+1].(float64)} }
		l = append(l, strip{stretch{a: at(0), b: at(2)}, [2]string{s[4].(string), s[5].(string)}})
	}
	return l
}

// opposite is the other name of a runway: 27R for 09L.
func opposite(rwy string) string {
	side := strings.TrimLeft(rwy, "0123456789")
	return fmt.Sprintf("%02d", (number(rwy)+17)%36+1) + map[string]string{"L": "R", "R": "L", "C": "C"}[side]
}

func number(rwy string) int {
	n, _ := strconv.Atoi(strings.TrimRight(rwy, "LRC"))
	return n
}

func runways(r geo.Row, add adder) {
	var names []string
	for _, s := range strips(r) {
		a, b := s.names[0], s.names[1]
		if opposite(a) != b {
			add("opposite "+a+"/"+b, "%s is not opposite to %s", b, a)
		}
		if m := s.length(); m < 300 || m > 5500 {
			add("length "+a, "%.0f m", m)
		}
		if hdg := geo.Norm360(s.vector().Hdg() - r.MagVar); math.Abs(geo.AngDiff(hdg, float64(number(a))*10)) > 25 {
			add("heading "+a, "its thresholds give %03.0f degrees magnetic", hdg)
		}
		if m := (stretch{a: r.A, b: s.a}).length(); m > 10000 {
			add("far "+a, "%.0f m from the first runway", m)
		}
		for _, n := range s.names {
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
		if !localizer(f) {
			add("ils "+rwy+" "+f, "not a localizer frequency")
		}
	}
}

// localizer tells whether a frequency is one of the 40 channels: 108.10, 108.15, 108.30... 111.95.
func localizer(s string) bool {
	v, err := strconv.ParseFloat(s, 64)
	khz := int(math.Round(v * 1000))
	return err == nil && math.Abs(v*1000-float64(khz)) < 1e-6 && khz >= 108100 && khz <= 111950 && khz%50 == 0 && khz/100%2 == 1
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
			add(band+" "+s, "outside the band")
		}
		if v, _ := strconv.ParseFloat(s, 64); v == 121.5 || v == 243 {
			add(band+" "+s, "a distress frequency: Ogma moves the tower")
		}
	}
	for k, v := range r.Nav {
		switch k {
		case "t":
			if !reTacan.MatchString(v) {
				add("nav t "+v, "not a TACAN channel")
			}
		case "v", "n":
			if !inside(v, k) {
				add("nav "+k+" "+v, "outside the band")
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
	if len(c.Edges) == 0 {
		return "no segment"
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
