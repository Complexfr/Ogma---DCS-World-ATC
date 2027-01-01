package nlu

import (
	"strings"
	"testing"

	"ogma/internal/domain/geo"
)

// Phrases actually transcribed during a flight, with their recognition errors.
func TestHeardInFlight(t *testing.T) {
	for _, c := range []struct {
		text, intent, rwy string
		dist              float64
	}{
		{"Batumirport, one ship, Nomad two four complex, one minute vertical, request overhead break.", "overhead", "", 0},
		{"Overhead approach runway 131500 feet report five miles initial.", "overhead", "13", 5},
		{"Batumi Colt one one five hundred kilometres runway one three.", "", "13", 0},
		{"Called one one five miles from one three one thousand feet.", "inbound", "", 5},
		{"Call twenty one five miles in shore.", "initial", "", 5},
		{"Colt one one landing runway one three reports Janon.", "landing", "13", 0},
		{"Colt one one gear down.", "ack", "", 0},
		{"Call it one one gear down", "ack", "", 0},
		{"Cult one one will report on final.", "ack", "", 0},
		{"Cult one one established and final runway one three.", "final", "13", 0},
		{"Batman worked twenty one requests long final runway one tree.", "final", "13", 0},
		{"Colton won final honor one three.", "final", "13", 0},
		{"Call it one one landing or the one trigger down check.", "landing", "", 0},
		{"Colt one one landing runway one three gear down", "landing", "13", 0},
		{"Call 21 going around.", "goaround", "", 0},
		{"Colt 115 miles initial", "initial", "", 5},
		{"Colt 1-1, 11 miles north, inbound", "inbound", "", 11},
	} {
		p := Parse(c.text, "Colt 1-1", nil, geo.Batumi)
		if p.Intent != c.intent || p.Runway != c.rwy || p.Dist != c.dist {
			t.Errorf("%q -> %s %.2f runway %q %.0f NM norm=%q; want %s %q %.0f", c.text, p.Intent, p.Score, p.Runway, p.Dist, p.Norm, c.intent, c.rwy, c.dist)
		}
	}
}

func TestPlaces(t *testing.T) {
	at := func(n string) *geo.Airfield { return geo.FieldNamed("Caucase", n) }
	for _, c := range []struct{ from, text, station, point, intent string }{
		{"Batumi", "Kobuleti Tower, Colt one one, ten miles south, inbound for landing", "Kobuleti", "", ""},
		{"Batumi", "Cobuletti tower colt one one request landing", "Kobuleti", "", ""},
		{"Batumi", "Sanaki tower, Colt one one, inbound", "Senaki", "", "inbound"},
		{"Batumi", "Kutaisi, Colt 1-1, inbound for landing", "Kutaisi", "", ""},
		{"Maykop", "Krasnodar Center tower, Colt 1-1, request landing", "Krasnodar Center", "", ""},
		{"Maykop", "Mineral Nye Vody tower colt 1-1 inbound", "Mineralnye Vody", "", "inbound"},
		{"Batumi", "Colt 1-1, point north", "", "north", "position"},
		{"Batumi", "Colt 1-1, over point south, 2000 feet", "", "south", "position"},
		{"Batumi", "Colt 1-1, 10 miles north, inbound", "", "", "inbound"},
		{"Krymsk", "Colt 1-1 overhead Abinsk", "", "abinsk", "position"},
		{"Krymsk", "Colt 1-1 over a binsk", "", "abinsk", "position"},
		{"Senaki", "Colt 1-1, request entry via Nosiri for landing", "", "nosiri", ""},
		{"Senaki", "Colt 1-1 at River West", "", "river west", "position"},
		{"Kobuleti", "Colt 1-1, Black Sea point", "", "black sea", "position"},
		{"Maykop", "Colt 1-1 approaching Belorechensk", "", "belorechensk", "position"},
		{"Senaki", "Colt one one point Ketty Lurry.", "", "ketilari", "position"},
		{"Senaki", "Colt 1-1 over pointless Siri 2000 feet.", "", "nosiri", "position"},
		{"Senaki", "Colt one one point Ket", "", "ketilari", "position"},
		{"Senaki", "Pogoletti Tower, Colt 11, inbound", "Kobuleti", "", "inbound"},
		{"Senaki", "Cugoletti Tower, Colt one, five miles initial", "Kobuleti", "", "initial"},
		{"Batumi", "request overhead approach", "", "", "overhead"},
		{"Batumi", "Colt 1-1, where is point north", "", "north", "heading"},
		{"Batumi", "Colt 1-1 request taxi, departing via south point", "", "south", "taxi"},
	} {
		p := Parse(c.text, "Colt 1-1", nil, at(c.from))
		st := ""
		if p.Station != nil {
			st = p.Station.Name
		}
		if st != c.station || p.Point != c.point || c.intent != "" && p.Intent != c.intent {
			t.Errorf("%q -> airfield %q point %q %s norm=%q; want %q %q %s", c.text, st, p.Point, p.Intent, p.Norm, c.station, c.point, c.intent)
		}
	}
	// Every airfield and every point is understood in its own spelling.
	for _, f := range geo.Fields {
		if p := Parse(f.Name+" Tower, Colt 1-1, inbound for landing", "Colt 1-1", nil, f); p.Station != f && (p.Station == nil || p.Station.Name != f.Name) {
			t.Errorf("%s (%s) not recognised: %q", f.Name, f.Map, p.Norm)
		}
		for _, x := range f.Points {
			if p := Parse("Colt 1-1, over point "+x.Name, "Colt 1-1", nil, f); p.Point != x.Key {
				t.Errorf("%s, point %s understood as %q (%q)", f.Name, x.Name, p.Point, p.Norm)
			}
		}
	}
}

// A number read digit by digit just before or after the callsign keeps all its digits, and a runway
// takes two at most.
func TestDigitsBesideCallsign(t *testing.T) {
	for _, cs := range []string{"Colt 1-1", "Nomad 1-1", "Viper 2-1"} {
		for say, want := range map[string]string{
			"cleared to land runway three one, %":    "cleared to land runway 31",
			"squawk zero zero six one, %":            "squawk 0061",
			"heading three one zero, %":              "heading 310",
			"one zero one one, %":                    "1011",
			"one one eight decimal five, %":          "118 decimal 5",
			"%, squawk 0061":                         "squawk 0061",
			"runway one two two thousand feet, %":    "runway 12 2 thousand feet",
			"runway two seven one zero one three, %": "runway 27 1013",
		} {
			if q := ParseText(strings.Replace(say, "%", cs, 1), cs, nil, geo.Batumi); q.Norm != want || q.Callsign != cs {
				t.Errorf("%s, %s: %q", cs, say, q.Norm)
			}
		}
	}
}
