// Package config reads the settings of the program, all written in assets/config, once, when
// Ogma starts.
//
// Distances, delays and limits are in rules.ini. To add one: a line in the file, and a field
// of the same name in values.go (SafeRadius for safe_radius). Do not write a distance or a
// delay in the code: `go run ./tools/check` refuses it.
//
// What depends on the aircraft is in aircraft.ini (package aircraft), and what depends on the
// map or the country in theatres.ini (package geo).
package config

import (
	"errors"
	"fmt"
	"math/big"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"

	"ogma/assets"
)

func init() {
	if err := read(assets.Rules, groups()); err != nil {
		panic("assets/config/rules.ini: " + err.Error())
	}
}

// Local is the address of a port of this PC.
func Local(port int) string { return "127.0.0.1:" + strconv.Itoa(port) }

// units gives what a unit of the file is worth in the unit the code works in.
var units = map[string]struct{ of, worth string }{
	"m": {"m", "1"}, "km": {"m", "1000"}, "nm": {"m", "1852"},
	"ft": {"ft", "1"}, "kt": {"kt", "1"}, "deg": {"deg", "1"},
	"ms": {"time", "1000000"}, "s": {"time", "1000000000"}, "min": {"time", "60000000000"}, "h": {"time", "3600000000000"},
}

var reCapital = regexp.MustCompile(`([a-z0-9])([A-Z])`)

// key is the name of a field in the file: SafeRadius is safe_radius.
func key(field string) string {
	return strings.ToLower(reCapital.ReplaceAllString(field, "${1}_$2"))
}

// Section is a group of lines of a settings file, in the order of the file.
type Section struct {
	Name string
	Keys []string
	Of   map[string]string
}

// Sections reads the text of a settings file: [section], name = value, and comments after
// "#" or ";" at the start of a line, or after " #" at its end.
func Sections(text string) (l []Section, err error) {
	for i, line := range strings.Split(text, "\n") {
		line, _, _ = strings.Cut(" "+strings.TrimSpace(line), " #")
		if line = strings.TrimSpace(line); line == "" || line[0] == ';' {
			continue
		}
		if line[0] == '[' && line[len(line)-1] == ']' {
			l = append(l, Section{Name: line[1 : len(line)-1], Of: map[string]string{}})
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if !ok || len(l) == 0 {
			return nil, fmt.Errorf("line %d: expected name = value in a [section]", i+1)
		}
		s := &l[len(l)-1]
		if _, ok := s.Of[k]; ok {
			return nil, fmt.Errorf("line %d: %s is given twice in [%s]", i+1, k, s.Name)
		}
		s.Keys, s.Of[k] = append(s.Keys, k), v
	}
	return l, nil
}

// read fills the groups, and reports every mistake at once.
func read(text string, groups map[string]any) error {
	l, err := Sections(text)
	if err != nil {
		return err
	}
	var bad []error
	fail := func(s, k, format string, a ...any) {
		bad = append(bad, fmt.Errorf("[%s] %s: "+format, append([]any{s, k}, a...)...))
	}
	seen := map[string]bool{}
	for _, s := range l {
		g, ok := groups[s.Name]
		if !ok || seen[s.Name] {
			fail(s.Name, "section", "unknown or given twice")
			continue
		}
		seen[s.Name] = true
		known := map[string]bool{}
		eachField(g, func(k, unit string, f reflect.Value) error {
			known[k] = true
			if text, ok := s.Of[k]; !ok {
				fail(s.Name, k, "missing")
			} else if err := set(f, text, unit); err != nil {
				fail(s.Name, k, "%w", err)
			}
			return nil
		})
		for _, k := range s.Keys {
			if !known[k] {
				fail(s.Name, k, "unknown")
			}
		}
	}
	for name := range groups {
		if !seen[name] {
			fail(name, "section", "missing")
		}
	}
	return errors.Join(bad...)
}

// set writes one value in its field, converted to the unit the code works in.
func set(f reflect.Value, text, unit string) error {
	if ok, err := setWords(f, text); ok {
		return err
	}
	w := strings.Fields(text)
	if f.Type() == reflect.TypeFor[time.Duration]() {
		unit = "time"
	}
	seconds := unit == "s" // a delay used in a calculation: a number of seconds
	if seconds {
		unit = "time"
	}
	want := 1
	if unit != "" {
		want = 2
	}
	if len(w) != want {
		return fmt.Errorf("%q should be a number%s", text, map[bool]string{true: " and its unit"}[unit != ""])
	}
	n, ok := new(big.Rat).SetString(w[0]) // exact: 1.6 nm is the same number as 1.6*1852 in Go
	if !ok {
		return fmt.Errorf("%q is not a number", w[0])
	}
	if unit != "" {
		u := units[w[1]]
		if u.of != unit {
			return fmt.Errorf("%q is not a unit of %s", w[1], unit)
		}
		worth, _ := new(big.Rat).SetString(u.worth)
		n.Mul(n, worth)
	}
	if seconds {
		n.Quo(n, big.NewRat(int64(time.Second), 1))
	}
	if f.Kind() == reflect.Float64 {
		x, _ := n.Float64()
		f.SetFloat(x)
		return nil
	}
	x, err := strconv.ParseInt(n.RatString(), 10, 64)
	if err != nil {
		return fmt.Errorf("%q should be a whole number", text)
	}
	f.SetInt(x)
	return nil
}
