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

// unnamed is what a controller says of a type without a name.
const unnamed = "aircraft"

// seen is a type as DCS describes it.
type seen struct {
	typ        string
	helicopter bool // the file does not have this type, and DCS says that it is a helicopter
}

var (
	mu    sync.Mutex
	known = map[seen]Type{}
)

// Of describes the type given by DCS, even one that the file does not have.
func Of(typ string) Type { return Seen(typ, false) }

// Seen does the same when DCS says whether it is a helicopter. It only matters for a type that the
// file does not have, a new mod for example: it gets the lines of [helicopter].
func Seen(typ string, helicopter bool) Type {
	k := seen{typ, helicopter && !Known(typ)}
	mu.Lock()
	defer mu.Unlock()
	t, ok := known[k]
	if !ok {
		if len(known) > 1000 { // the names may come from the network
			clear(known)
		}
		t = find(k)
		known[k] = t
	}
	return t
}

func find(k seen) Type {
	t := Type{Name: strings.ReplaceAll(k.typ, "_", " "), Spoken: unnamed, Ils: true, Hook: true, Transponder: "3", Channels: true}
	u := strings.ToUpper(k.typ)
	if k.helicopter {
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

// Alike says whether both can fly in the same formation: a controller calls them by the same name.
// Without a name, they must be of the same type.
func Alike(a, b Type) bool {
	return a.Spoken == b.Spoken && (a.Spoken != unnamed || a.Name == b.Name)
}

// Known says whether the file has a line for this type.
func Known(typ string) bool {
	u := strings.ToUpper(typ)
	return slices.ContainsFunc(prefixes, func(x prefix) bool { return strings.HasPrefix(u, x.text) })
}
