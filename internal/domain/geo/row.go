package geo

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
)

// Row is an airfield as assets/airfields.json gives it, one per line, in the order of the
// maps, then of the names. Positions are latitude and longitude, in degrees; runway A is the
// first name of Runways, and its threshold is the origin of the airfield.
//
// How to fill each field: .agents/skills/airfields/SKILL.md.
type Row struct {
	Map     string     `json:"m"` // name of the map in Ogma: see theatres.ini
	Name    string     `json:"n"`
	Icao    string     `json:"i,omitempty"`
	A       [2]float64 `json:"a"` // threshold of runway A
	B       [2]float64 `json:"b"` // threshold of runway B
	Runways []string   `json:"r"` // their names, as DCS says them
	Alias   []string   `json:"alt,omitempty"`
	ElevFt  float64    `json:"e"`
	MagVar  float64    `json:"v"` // true heading minus DCS magnetic heading
	GridVar float64    `json:"g"` // direction in the DCS grid minus magnetic heading
	Vhf     string     `json:"f"` // tower frequencies, in MHz; "" if there is none
	Uhf     string     `json:"u"`
	Fm      string     `json:"l"`
	Side    int        `json:"s"` // pattern of runway A: -1 on the left, 1 on the right
	Circuit int        `json:"c"` // pattern altitude, in feet
	Max     int        `json:"x"` // highest altitude on arrival, in feet

	// Read on a chart, for the Caucasus only. An airfield without Holds has the usual
	// left-hand pattern in both directions, and its holding points at the runway edge.
	Apron   int                   `json:"ap,omitempty"`   // side of the parking, seen from runway A: -1 left, 1 right
	Holds   []string              `json:"h,omitempty"`    // names of the holding points of A and B
	HoldPos map[string][2]float64 `json:"hp,omitempty"`   // where they are, if the chart says it
	Vectors string                `json:"o,omitempty"`    // runways with safe radar vectoring: "A", "B", "AB"; "": the relief decides
	Calm    string                `json:"calm,omitempty"` // landing then take-off runway in light wind, such as "AB"
	Ways    [][]any               `json:"w,omitempty"`    // taxiways: name, then points in metres from threshold A

	Points     [][4]any          `json:"p,omitempty"`  // reporting points: name, latitude, longitude, runway "A" or "B", "" for all, "-" exit only
	Parking    []float64         `json:"k,omitempty"`  // main parking of DCS
	Strips     [][]any           `json:"st,omitempty"` // other runways: two thresholds, two names
	Ils        map[string]string `json:"il,omitempty"` // frequency for each runway
	Transition *[2]int           `json:"ta,omitempty"` // published altitude and level, if not those of the country
	Nav        map[string]string `json:"na,omitempty"` // t: TACAN, v: VOR, n: NDB; ti, vi, ni: their identifiers
	Rough      int               `json:"mu,omitempty"` // thresholds: 1 not from a chart, less accurate; 2 within a few hundred metres
	Guessed    int               `json:"gu,omitempty"` // 1: frequencies not found in the data of DCS
}

// ReadRows reads airfields.json. An unknown field is an error, not a silence.
func ReadRows(b []byte) (l []Row, err error) {
	if err := decode(bytes.NewReader(b), &l); err != nil {
		return nil, err
	}
	for _, r := range l {
		if err := r.shape(); err != nil {
			return nil, fmt.Errorf("%s|%s: %w", r.Map, r.Name, err)
		}
	}
	return l, nil
}

// decode reads one JSON value, and refuses an unknown field or anything after the value.
func decode(r io.Reader, to any) error {
	d := json.NewDecoder(r)
	d.DisallowUnknownFields()
	if err := d.Decode(to); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return errors.New("something follows the end of the data")
	}
	return nil
}

var reRunway = regexp.MustCompile(`^(0[1-9]|[12]\d|3[0-6])[LRC]?$`)

// shape tells what would stop the program when it reads this airfield.
func (r Row) shape() error {
	pair := func(n int) bool { return n == 0 || n == 2 }
	switch {
	case len(r.Runways) != 2 || !isRunway(r.Runways[0]) || !isRunway(r.Runways[1]):
		return errors.New("r: two runway names, such as 09L and 27R")
	case !pair(len(r.Alias)) || !pair(len(r.Holds)):
		return errors.New("alt, h: two names or none")
	case r.Side != 1 && r.Side != -1:
		return errors.New("s: 1 or -1")
	case !oneOf(r.Calm, "", "AA", "AB", "BA", "BB"):
		return errors.New("calm: two letters, A or B")
	case !pair(len(r.Parking)):
		return errors.New("k: a latitude and a longitude")
	case r.Rough < 0 || r.Rough > 2 || r.Guessed < 0 || r.Guessed > 1:
		return errors.New("mu: 0, 1 or 2; gu: 0 or 1")
	}
	return errors.Join(r.pointsShape(), r.stripsShape(), r.waysShape())
}

func (r Row) pointsShape() error {
	for _, p := range r.Points {
		if name, ok := p[0].(string); !ok || name == "" || name != strings.ToLower(name) || !numbers(p[1:3]) || !oneOf(p[3], "", "A", "B", "-") {
			return fmt.Errorf("p: %v", p)
		}
	}
	return nil
}

func (r Row) stripsShape() error {
	for _, s := range r.Strips {
		if len(s) != 6 || !numbers(s[:4]) || !isRunway(s[4]) || !isRunway(s[5]) {
			return fmt.Errorf("st: %v", s)
		}
	}
	return nil
}

func (r Row) waysShape() error {
	for _, w := range r.Ways {
		if len(w) < 3 {
			return fmt.Errorf("w: %v", w)
		}
		if _, ok := w[0].(string); !ok {
			return fmt.Errorf("w: %v", w)
		}
		for _, p := range w[1:] {
			if xy, ok := p.([]any); !ok || len(xy) != 2 || !numbers(xy) {
				return fmt.Errorf("w: %v", w)
			}
		}
	}
	return nil
}

func numbers(l []any) bool {
	for _, x := range l {
		if _, ok := x.(float64); !ok {
			return false
		}
	}
	return true
}

func oneOf(x any, l ...string) bool {
	for _, s := range l {
		if x == s {
			return true
		}
	}
	return false
}

func isRunway(x any) bool {
	s, ok := x.(string)
	return ok && reRunway.MatchString(s)
}
