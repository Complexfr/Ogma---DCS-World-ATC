package main

import (
	"archive/zip"
	"bytes"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fullAsk(m, from string) mizAsk {
	return mizAsk{Name: "Essai", Map: m, From: from, Plane: "FA-18C_hornet", Side: "blue", Seats: 2, Start: "froid", Date: "2016-06-21", Time: "09:30", Cloud: "Preset13", Base: 5000, Temp: 18, QNH: 1009,
		Wind: [3]mizWind{{270, 10}, {280, 20}, {290, 45}}, Turb: 5, Vis: 60, Arr: 2, Dep: 2, Loc: 1, Every: 4, Kind: "mixte", Foes: 3, Foe: "MiG-29S", Skill: "High", FoeAz: -1, FoeArmed: true, FoeAlt: 24000,
		Awacs: true, Tanker: "KC135MPRS", TankCh: 25, Range: true, NoFly: true, NfAz: -1, NfTop: 10000, Alt: 12000, Dist: 20, Az: -1}
}

func fr(s string) string { return s }

func mizPart(t *testing.T, b []byte, name string) string {
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	f, err := z.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	x, _ := io.ReadAll(f)
	return string(x)
}

// Les noms de cartes sont ceux que DCS donne à Ogma en vol.
func TestCreateTheatres(t *testing.T) {
	for n, m := range mizAll().Maps {
		if theatres[m.Theatre] != n {
			t.Errorf("%s : %q", n, m.Theatre)
		}
	}
}

// La projection doit retomber sur les positions de DCS.
func TestCreateProjection(t *testing.T) {
	for n, m := range mizAll().Maps {
		for f, g := range m.Air {
			a := fieldNamed(n, f)
			x, y := m.project(a.Geo(dirVec(a.Course).Mul(a.Length / 2)))
			if d := math.Hypot(x-g.X, y-g.Y); d > 3500 {
				t.Errorf("%s, %s : %.0f m", n, f, d)
			}
		}
	}
}

// Chaque terrain de chaque carte donne une mission, avec tous les départs.
func TestCreateEverywhere(t *testing.T) {
	out := os.Getenv("OGMA_MIZ")
	n := 0
	for m, d := range mizAll().Maps {
		for f, g := range d.Air {
			q := fullAsk(m, f)
			q.Start = mizStarts[n%4]
			n++
			b, brief, _, err := makeMiz(q, fr)
			if err != nil {
				if len(g.P) > 12 && !strings.Contains(err.Error(), "places") {
					t.Errorf("%s, %s : %v", m, f, err)
				}
				q.Start = "piste"
				if b, brief, _, err = makeMiz(q, fr); err != nil {
					t.Errorf("%s, %s : %v", m, f, err)
					continue
				}
			}
			if strings.Contains(brief, "%!") || strings.Contains(brief, "NaN") {
				t.Errorf("%s, %s : %s", m, f, brief)
			}
			if out != "" && n%9 == 0 {
				os.WriteFile(filepath.Join(out, strings.ReplaceAll(m+"_"+f, "/", "-")+".miz"), b, 0o644)
			}
		}
	}
	t.Log(n, "terrains")
}

// Deux avions ne partagent jamais une place, et chacun tient dans la sienne.
func TestCreateParking(t *testing.T) {
	q := fullAsk("Caucase", "Batumi")
	q.Seats, q.Dep, q.Loc = 4, 3, 1
	b, _, _, err := makeMiz(q, fr)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, l := range strings.Split(mizPart(t, b, "mission"), "\n") {
		if s := strings.TrimSpace(l); strings.HasPrefix(s, `["parking"]`) {
			if seen[s] {
				t.Error("place prise deux fois :", s)
			}
			seen[s] = true
		}
	}
	if len(seen) < 7 {
		t.Error("places :", len(seen))
	}
}

func TestCreateCarrier(t *testing.T) {
	for _, x := range [][2]string{{"Caucase", "Batumi"}, {"Caucase", "Tbilisi"}, {"Syrie", "Akrotiri"}, {"Kola", "Kirkenes"}, {"Sinaï", "Ramat David"}, {"Golfe Persique", "Khasab"}, {"Normandie", "Bazenville"}} {
		if fieldNamed(x[0], x[1]) == nil {
			t.Error("terrain absent", x)
			continue
		}
		q := fullAsk(x[0], x[1])
		q.Boat, q.Start = "Stennis", "bateau"
		_, brief, _, err := makeMiz(q, fr)
		if err != nil {
			t.Error(x, err)
			continue
		}
		for _, l := range strings.Split(brief, "\n") {
			if strings.HasPrefix(l, "Porte") || strings.HasPrefix(l, "Face") {
				t.Log(x[1], l)
			}
		}
	}
	q := fullAsk("Nevada", "Nellis")
	q.Boat = "Stennis"
	if _, _, _, err := makeMiz(q, fr); err == nil {
		t.Error("porte-avions dans le désert")
	}
}

// Ce que la mission contient, Ogma doit le relire : zones et canaux radio.
func TestCreateReadBack(t *testing.T) {
	b, brief, notes, err := makeMiz(fullAsk("Caucase", "Batumi"), fr)
	if err != nil {
		t.Fatal(err)
	}
	t.Log(brief, notes)
	s := mizPart(t, b, "mission")
	for _, w := range []string{`"Range"`, `"No fly Alpha below 10000 ft"`, `"Magic11"`, `"Batumi Tower"`} {
		if !strings.Contains(s, w) {
			t.Error("absent :", w)
		}
	}
	if l, top, r, ok := areaKind("No fly Alpha below 10000 ft"); !ok || r || top != 10000 || l != "Alpha" {
		t.Error(l, top, r, ok)
	}
	q := fullAsk("Irak", "Balad")
	if _, _, _, err := makeMiz(q, fr); err == nil {
		t.Error("Irak accepté")
	}
}

// Chaque avion pilotable donne une mission, seul ou à huit.
func TestCreatePlanes(t *testing.T) {
	for _, p := range mizAll().Planes {
		if !p.Fly {
			continue
		}
		for _, kind := range []string{"mixte", "transport", "chasse", "helico", "ancien"} {
			q := fullAsk("Caucase", "Kutaisi")
			q.Plane, q.Kind, q.Seats, q.Start = p.ID, kind, 8, "piste"
			q.Side = map[bool]string{true: "red", false: "blue"}[strings.HasPrefix(p.ID, "Su")]
			_, brief, _, err := makeMiz(q, fr)
			if err != nil || strings.Contains(brief, "%!") {
				t.Error(p.ID, kind, err)
			}
		}
	}
	for n, arms := range mizFoes {
		q := fullAsk("Caucase", "Kutaisi")
		q.Foe, q.FoeCum = n, true
		b, _, _, err := makeMiz(q, fr)
		if err != nil || mizAll().plane(n) == nil {
			t.Error(n, err)
			continue
		}
		for _, c := range arms {
			if !strings.Contains(mizPart(t, b, "mission"), c) {
				t.Error(n, c)
			}
		}
	}
}
