// Package aircraft knows what each type of DCS aircraft can do. Everything is written in
// assets/config/aircraft.ini: the code never tests the name of an aircraft.
package aircraft

import (
	"slices"
	"strings"
	"sync"

	"ogma/assets"
	"ogma/internal/config"
)

// Type is an aircraft type. The names of the fields are those of the file.
type Type struct {
	Name        string // for the window
	Spoken      string // for the radio
	Helicopter  bool
	Heavy       bool
	Pressure    string // inhg, mmhg, hpa, or nothing: that of the country
	Ils         bool
	Hook        bool
	Deck        bool
	Tanker      bool
	Transponder string // its modes: 1234
	Srs         bool   // SRS reads the transponder in the cockpit
	Channels    bool   // the numbers of the radio channels are known
}

// prefix is the start of some types, in capital letters, with the lines that concern them.
type prefix struct {
	text string
	of   config.Section
}

// prefixes, from the shortest to the longest: the last one that applies wins.
var prefixes = func() []prefix {
	l, err := read(assets.Aircraft)
	if err != nil {
		panic("assets/config/aircraft.ini: " + err.Error())
	}
	return l
}()

func read(text string) (l []prefix, err error) {
	sections, err := config.Sections(text)
	for _, s := range sections {
		if err := config.Fill(s, new(Type)); err != nil {
			return nil, err
		}
		for _, x := range strings.Split(s.Name, ",") {
			l = append(l, prefix{strings.ToUpper(strings.TrimSpace(x)), s})
		}
	}
	slices.SortStableFunc(l, func(a, b prefix) int { return len(a.text) - len(b.text) })
	return l, err
}

var (
	mu     sync.Mutex
	known  = map[string]Type{}
	rotors = map[string]bool{} // types that the file does not have, helicopters according to DCS
)

// Rotor says that DCS gives this type as a helicopter. It only matters for a type that the file
// does not have, a new mod for example: it gets the lines of [helicopter].
func Rotor(typ string) {
	if typ == "" || Known(typ) {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	if !rotors[typ] && len(rotors) < 1000 {
		rotors[typ] = true
		delete(known, typ)
	}
}

// Of describes the type given by DCS, even one that the file does not have.
func Of(typ string) Type {
	mu.Lock()
	defer mu.Unlock()
	t, ok := known[typ]
	if !ok {
		if len(known) > 1000 { // the names may come from the network
			clear(known)
		}
		t = find(typ)
		known[typ] = t
	}
	return t
}

// find reads the file (mu held).
func find(typ string) Type {
	t := Type{Name: strings.ReplaceAll(typ, "_", " "), Spoken: "aircraft", Ils: true, Hook: true, Transponder: "3", Channels: true}
	u := strings.ToUpper(typ)
	if rotors[typ] {
		u = "HELICOPTER"
	}
	for _, x := range prefixes {
		if strings.HasPrefix(u, x.text) {
			config.Fill(x.of, &t) // checked when the file was read
		}
	}
	if t.Transponder == "none" {
		t.Transponder = ""
	}
	t.Hook, t.Deck = t.Hook && !t.Helicopter, t.Deck || t.Helicopter
	return t
}

// Known says whether the file has a line for this type.
func Known(typ string) bool {
	u := strings.ToUpper(typ)
	return slices.ContainsFunc(prefixes, func(x prefix) bool { return strings.HasPrefix(u, x.text) })
}
