package main

import (
	"math"
	"strings"
	"testing"
	"time"
)

// Phrases réellement transcrites pendant un vol, avec leurs erreurs d'écoute.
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
		p := parse(c.text, "Colt 1-1", nil, batumi)
		if p.Intent != c.intent || p.Runway != c.rwy || p.Dist != c.dist {
			t.Errorf("%q -> %s %.2f piste %q %.0f NM norm=%q ; attendu %s %q %.0f", c.text, p.Intent, p.Score, p.Runway, p.Dist, p.Norm, c.intent, c.rwy, c.dist)
		}
	}
}

func TestPlaces(t *testing.T) {
	at := func(n string) *Airfield { return fieldNamed("Caucase", n) }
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
		p := parse(c.text, "Colt 1-1", nil, at(c.from))
		st := ""
		if p.Station != nil {
			st = p.Station.Name
		}
		if st != c.station || p.Point != c.point || c.intent != "" && p.Intent != c.intent {
			t.Errorf("%q -> terrain %q point %q %s norm=%q ; attendu %q %q %s", c.text, st, p.Point, p.Intent, p.Norm, c.station, c.point, c.intent)
		}
	}
	// Chaque terrain et chaque point se comprend dans sa propre orthographe.
	for _, f := range fields {
		if p := parse(f.Name+" Tower, Colt 1-1, inbound for landing", "Colt 1-1", nil, f); p.Station != f && (p.Station == nil || p.Station.Name != f.Name) {
			t.Errorf("%s (%s) non reconnu : %q", f.Name, f.Map, p.Norm)
		}
		for _, x := range f.Points {
			if p := parse("Colt 1-1, over point "+x.Name, "Colt 1-1", nil, f); p.Point != x.Key {
				t.Errorf("%s, point %s compris %q (%q)", f.Name, x.Name, p.Point, p.Norm)
			}
		}
	}
}

// fly prépare une séance sur un terrain et une piste donnés.
func fly(t *testing.T, f *Airfield, rwy, place string) *rig {
	r := &rig{t: t, e: newEngine(f), s: newSim(f), now: time.Unix(1e9, 0)}
	r.e.Now = func() time.Time { return r.now }
	r.e.Out = func(p *Pilot, s string) { r.last = s; r.out = append(r.out, s) }
	r.e.Force = rwy
	r.s.Place(place)
	r.p = r.e.Pilot("own", "Colt 1-1")
	r.run(3)
	return r
}

// Départ et arrivée par chaque point, sur les deux pistes de chaque terrain détaillé.
func TestEveryCaucasusField(t *testing.T) {
	for _, f := range fields {
		if f.Map != "Caucase" {
			continue
		}
		for _, rwy := range []string{f.RwyA, f.RwyB} {
			t.Run(f.Name+" "+rwy, func(t *testing.T) {
				r := fly(t, f, rwy, "parking")
				r.hear(f.Name + " Tower, Colt 1-1, request taxi")
				r.want("holding point")
				r.want("runway " + rwy)
				r.run(10)
				r.until(400, "arrêt", func() bool { return r.stopped() && len(r.s.Own.q) == 0 })
				if r.e.Tr.Own.onRunway(f) {
					t.Error("point d'arrêt sur la piste")
				}
				r.hear("Colt 1-1 ready for departure")
				r.want("cleared for takeoff")
				r.until(400, "envol", func() bool { return r.p.Phase == phDep })
				for _, pt := range f.Points {
					if !f.Allowed(pt, rwy) {
						continue
					}
					r := fly(t, f, rwy, "inbound")
					// 6 milles au-delà du point, vu du terrain.
					u := pt.Pos.Sub(f.Center())
					r.s.Own.pos = pt.Pos.Add(u.Mul(6 * nm / u.Len()))
					r.s.Own.q = []wp{{pt.Pos.Add(u.Mul(5 * nm / u.Len())), 1500, 200, "hold"}}
					r.run(4)
					r.hear(f.Name + " Tower, Colt 1-1, inbound for landing via point " + pt.Name)
					r.want("via point " + pt.Name)
					r.until(400, "point "+pt.Name, func() bool { return r.e.Tr.Own.Pos.Sub(pt.Pos).Len() < 1.2*nm })
					r.hear("Colt 1-1, point " + pt.Name)
					if strings.Contains(r.last, "via point") || !strings.Contains(r.last, "runway "+rwy) {
						t.Errorf("au point %s : %q", pt.Name, r.last)
					}
					r.until(900, "clairance depuis "+pt.Name, r.said("cleared to land"))
					r.until(300, "dégagement", r.said("report runway vacated"))
				}
			})
		}
	}
}

func TestFieldsData(t *testing.T) {
	if len(fields) < 250 {
		t.Fatal(len(fields), "terrains")
	}
	for _, f := range fields {
		n := 0
		for _, r := range f.RwyA {
			if r >= '0' && r <= '9' {
				n = n*10 + int(r-'0')
			}
		}
		if d := math.Abs(angDiff(f.Course-f.MagVar, float64(n)*10)); d > 25 {
			t.Errorf("%s : piste %s, cap magnétique %.0f", f.Name, f.RwyA, norm360(f.Course-f.MagVar))
		}
		if f.Length < 300 || f.Length > 5500 || f.MaxFt < f.CircuitFt || float64(f.CircuitFt) < f.ElevFt+500 {
			t.Errorf("%s : longueur %.0f, circuit %d, max %d, altitude %.0f", f.Name, f.Length, f.CircuitFt, f.MaxFt, f.ElevFt)
		}
		if f.Runway(f.RwyA) != f.RwyA || f.Runway(f.RwyB) != f.RwyB {
			t.Errorf("%s : pistes %s %s confondues", f.Name, f.RwyA, f.RwyB)
		}
	}
}

func TestSwitchField(t *testing.T) {
	r := fly(t, batumi, "", "inbound")
	lat, lon := batumi.Geo(r.e.Tr.Own.Pos)
	r.hear("Kobuleti Tower, Colt 1-1, inbound for landing")
	r.want("Kobuleti Tower")
	if r.e.F.Name != "Kobuleti" {
		t.Fatal(r.e.F.Name)
	}
	if a, b := r.e.F.Geo(r.e.Tr.Own.Pos); math.Abs(a-lat) > 0.002 || math.Abs(b-lon) > 0.002 {
		t.Error("position déplacée", a-lat, b-lon)
	}
	r.hear("Colt 1-1 request vectors runway 25")
	r.want("unable vectors")
	// Suivi automatique du terrain le plus proche, sans contact radio.
	e := newEngine(batumi)
	e.Pilot("own", "Colt 1-1")
	k := fieldNamed("Caucase", "Kutaisi")
	e.Tr.SetOwn(Obs{Lat: k.Lat, Lon: k.Lon, AltM: 50, AGLm: 1}, time.Now())
	if !e.Follow() || e.F != k {
		t.Error("terrain le plus proche non suivi :", e.F.Name)
	}
}

// Une clairance déjà donnée n'est pas répétée en entier.
func TestShortAnswers(t *testing.T) {
	r := newRig(t, "downwind")
	r.hear("downwind runway 13")
	r.until(200, "finale", r.leg("final"))
	r.hear("Colt 1-1 final")
	r.want("cleared to land")
	r.hear("Colt one one gear down")
	if r.last != "" {
		t.Error("réponse inutile :", r.last)
	}
	r.run(27)
	r.hear("Colt one one landing runway one three")
	if strings.Contains(r.last, "wind") {
		t.Error("clairance répétée :", r.last)
	}
}
