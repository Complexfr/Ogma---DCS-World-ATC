package nlu

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"ogma/internal/config"
	"ogma/internal/domain/geo"
)

// ParseLocal reads local procedures. bad says what is refused, line by line: the file may be
// written by hand, or come from another player.
func ParseLocal(s string) (l []localField, bad []string) {
	r := &localReader{}
	for i, x := range strings.Split(strings.TrimPrefix(s, "\ufeff"), "\n") {
		x = strings.TrimSpace(x)
		if x == "" || x[0] == '#' {
			continue
		}
		if err := r.line(x); err != nil {
			bad = append(bad, fmt.Sprintf("line %d: %v", i+1, err))
		}
	}
	return r.fields, append(bad, unknownPoints(r.fields)...)
}

// unknownPoints lists the recoveries whose point to report is not one of the airfield, once every
// section is read. They still work: ATC asks for a report at a distance.
func unknownPoints(l []localField) (bad []string) {
	points := map[*geo.Airfield][]localPoint{} // they replace those of the airfield
	for _, f := range l {
		if len(f.points) > 0 {
			points[geo.FieldNamed(f.MapName, f.Field)] = f.points
		}
	}
	for _, f := range l {
		at := geo.FieldNamed(f.MapName, f.Field)
		for _, p := range f.procs {
			known := at.Point(strings.ToLower(p.Report)) != nil
			if own := points[at]; own != nil {
				known = slices.ContainsFunc(own, func(x localPoint) bool { return strings.EqualFold(x.name, p.Report) })
			}
			if p.Report != "" && !known {
				bad = append(bad, fmt.Sprintf("%s, %s: no point %q, ATC will ask for a report by distance", f.Field, p.Name, p.Report))
			}
		}
	}
	return bad
}

// localReader reads procedures.txt, one line after the other.
type localReader struct {
	fields []localField
	at     *geo.Airfield       // airfield of the section, nil if it is not known
	alts   map[string][]string // ways to say each procedure, kept for the next runway
}

func (r *localReader) line(x string) error {
	if x[0] == '[' {
		return r.section(x)
	}
	if r.at == nil {
		if r.alts == nil {
			return errors.New("before any [Map | Airfield]")
		}
		return nil // the section is already refused
	}
	f := &r.fields[len(r.fields)-1]
	k, v, _ := strings.Cut(x, " ")
	if err := r.word(f, k, strings.TrimSpace(v)); err != nil {
		f.refused[k] = true
		return err
	}
	f.good++
	return nil
}

func (r *localReader) word(f *localField, k, v string) error {
	switch k {
	case "calm":
		if v == "" || !r.runway(v) {
			return fmt.Errorf("no runway %q", v)
		}
		f.calm = v
	case "tail":
		return r.tail(f, v)
	case "circuit":
		return r.circuit(f, v)
	case "point":
		return r.point(f, v)
	case "dep", "rec":
		return r.procedure(f, k, v)
	default:
		return fmt.Errorf("unknown word %q", k)
	}
	return nil
}

// runway tells whether the airfield has a runway in this direction, with its side or not; "" is
// any of them.
func (r *localReader) runway(way string) bool {
	return way == "" || slices.ContainsFunc(r.at.RunwayNames(), func(n string) bool { return n == way || strings.TrimRight(n, "LRC") == way })
}

func (r *localReader) tail(f *localField, v string) error {
	n, err := strconv.ParseFloat(v, 64)
	if err != nil || !(n >= 0 && n <= config.Procedures.TailMax) { // NaN is refused too
		return fmt.Errorf("tailwind %q", v)
	}
	f.tail, f.still = n, true
	return nil
}

func (r *localReader) circuit(f *localField, v string) error {
	n, err := strconv.Atoi(v)
	if h := n - int(r.at.ElevFt); err != nil || h < config.Procedures.CircuitLow || h > config.Procedures.CircuitHigh {
		return fmt.Errorf("pattern at %q feet, for an airfield at %.0f feet", v, r.at.ElevFt)
	}
	f.circuit = n
	return nil
}

func (r *localReader) section(x string) error {
	r.at, r.alts = nil, map[string][]string{}
	a, b, _ := strings.Cut(strings.Trim(x, "[]"), "|")
	a, b = strings.TrimSpace(a), strings.TrimSpace(b)
	if r.at = geo.FieldNamed(a, b); r.at == nil {
		return fmt.Errorf("no airfield %q on the map %q", b, a)
	}
	r.fields = append(r.fields, localField{MapName: a, Field: b, refused: map[string]bool{}})
	return nil
}

func (r *localReader) point(f *localField, v string) error {
	name, rest, _ := strings.Cut(v, "=")
	p := localPoint{name: strings.TrimSpace(name)}
	if n, _ := fmt.Sscan(rest, &p.lat, &p.lon); n != 2 || p.name == "" {
		return errors.New("a point is: NAME = latitude longitude")
	}
	if d := r.at.Local(p.lat, p.lon).Len(); !(d <= config.Procedures.PointFar) { // NaN is refused too
		return fmt.Errorf("point %s is too far from the airfield", p.name)
	}
	f.points = append(f.points, p)
	return nil
}

func (r *localReader) procedure(f *localField, kind, v string) error {
	name, rest, _ := strings.Cut(v, "=")
	p := geo.LocalProc{Name: strings.TrimSpace(name), Rec: kind == "rec"}
	c := strings.Split(rest, "|")
	for i := range c {
		c[i] = strings.TrimSpace(c[i])
	}
	switch {
	case p.Name != "" && !p.Rec && len(c) == 3:
		p.Way, p.Text = c[1], c[2]
	case p.Name != "" && p.Rec && len(c) == 4:
		p.Way, p.Report, p.Text = c[1], c[2], c[3]
	default:
		return fmt.Errorf("%s: see the model at the top of procedures.txt", kind)
	}
	switch {
	case !r.runway(p.Way):
		return fmt.Errorf("%s: no runway %q", p.Name, p.Way)
	case p.Text == "":
		return fmt.Errorf("%s: no instructions", p.Name)
	case len(f.procs) >= config.Procedures.Most:
		return fmt.Errorf("%s: more than %d procedures", p.Name, config.Procedures.Most)
	}
	if p.Alts = r.said(kind, p.Name, c[0]); len(p.Alts) == 0 {
		return fmt.Errorf("%q cannot be said", p.Name)
	}
	f.procs = append(f.procs, p)
	return nil
}

// said gives the ways to say a procedure: those of its line, and those of the lines before for
// the other runways; its name if there is none.
func (r *localReader) said(kind, name, ways string) []string {
	key := kind + name
	add := func(a string) {
		if a = plain(a); a != "" && !slices.Contains(r.alts[key], a) && len(r.alts[key]) < config.Procedures.Ways {
			r.alts[key] = append(r.alts[key], a)
		}
	}
	for _, a := range strings.Split(ways, ",") {
		add(a)
	}
	if len(r.alts[key]) == 0 {
		add(name)
	}
	return r.alts[key]
}

// plain keeps what a voice can say.
func plain(s string) string {
	return strings.Join(strings.Fields(reClean.ReplaceAllString(strings.ToLower(s), " ")), " ")
}
