package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ogma/internal/domain/geo"
)

func TestMain(m *testing.M) {
	os.Chdir("../..") // the commands work from the root of the repository
	os.Exit(m.Run())
}

func loaded(t *testing.T) *data {
	d, err := load()
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// The same as: go run ./tools/airfields
func TestShippedData(t *testing.T) {
	if err := check(loaded(t)); err != nil {
		t.Error(err)
	}
}

// Each rule sees the mistake it is made for.
func TestRules(t *testing.T) {
	for rule, spoil := range map[string]func(*geo.Row){
		"ils 13":      func(r *geo.Row) { r.Ils = map[string]string{"13": "110.4"} },
		"ils 18":      func(r *geo.Row) { r.Ils = map[string]string{"18": "110.3"} },
		"nav n":       func(r *geo.Row) { r.Nav = map[string]string{"n": "205000"} },
		"nav v":       func(r *geo.Row) { r.Nav = map[string]string{"v": "113."} },
		"nav t":       func(r *geo.Row) { r.Nav = map[string]string{"t": "127X"} },
		"nav ti":      func(r *geo.Row) { r.Nav = map[string]string{"ti": "ABC"} },
		"vhf":         func(r *geo.Row) { r.Vhf = "121.5" },
		"uhf":         func(r *geo.Row) { r.Uhf = "131.0" },
		"opposite 13": func(r *geo.Row) { r.Runways = []string{"13", "30"} },
		"runway 31":   func(r *geo.Row) { r.Strips = [][]any{{41.0, 41.0, 41.1, 41.1, "13L", "31"}} },
		"order":       func(r *geo.Row) { r.Name = "Aaa" },
		"map":         func(r *geo.Row) { r.Map = "Lune" },
		"format":      func(r *geo.Row) { r.ElevFt++ },
	} {
		d := loaded(t)
		spoil(&d.rows[1]) // Batumi
		if !slices.ContainsFunc(rules(d), func(f finding) bool { return f.rule == rule }) {
			t.Errorf("%s: not seen", rule)
		}
	}
}

func TestChartRules(t *testing.T) {
	d := loaded(t)
	for _, c := range []geo.Chart{
		{Map: "Syrie", Name: "Nowhere"},
		{Map: "Syrie", Name: "Hama"}, // origin at 0, 0
		{Map: "Syrie", Name: "Hama", Origin: [2]float64{35.118, 36.711}, Nodes: []float64{0, 0}, Names: []string{""}, Edges: []int{0, 1, 0}},
		{Map: "Syrie", Name: "Hama", Origin: [2]float64{35.118, 36.711}, Names: []string{""}, Holds: [][4]any{{"A", "1", 2.0, ""}}},
	} {
		if broken(d, &c) == "" {
			t.Errorf("accepted: %+v", c)
		}
	}
}

func TestKnown(t *testing.T) {
	for _, bad := range []string{"a|b = why", "a|b|c", "a|b|c = ", "a|b|c = x\na|b|c = y"} {
		if _, err := parseKnown(bad); err == nil {
			t.Errorf("accepted: %q", bad)
		}
	}
	m, err := parseKnown("# a comment\nS|A|old = no longer true\nS|A|kept = because\nS|A|dcs ils 09 = only the audit sees it\n")
	if err != nil {
		t.Fatal(err)
	}
	got := m.compare([]finding{{"S|A", "kept", ""}, {"S|A", "new", "text"}}, func(f finding) bool { return !f.fromDcs() })
	if len(got) != 2 || !strings.HasPrefix(got[0], "S|A|new") || !strings.HasPrefix(got[1], "S|A|old") {
		t.Error(got)
	}
}

// A chart printed, then stored, is the same; storing twice gives the same bytes.
func TestChartFile(t *testing.T) {
	d := loaded(t)
	file := filepath.Join(t.TempDir(), "x.gz")
	var size [2]int
	for i := range size {
		if err := writeCharts(file, d.dcs); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(file)
		size[i] = len(b)
		l, err := geo.ReadCharts(b)
		x, _ := json.Marshal(d.dcs)
		if y, _ := json.Marshal(l); err != nil || string(x) != string(y) {
			t.Fatal("the charts change", err)
		}
	}
	if size[0] != size[1] {
		t.Error(size)
	}
}

// fakeDcs writes an installed map with what the test wants. The model is that of the files of DCS.
func fakeDcs(t *testing.T, beacons, radio string) string {
	dir := t.TempDir()
	land := filepath.Join(dir, "Mods", "terrains", "Caucasus")
	os.MkdirAll(land, 0o755)
	for name, text := range map[string]string{
		"entry.lua": "theatre = {\n\t['id'] = \"Caucasus\";\n}\n", "Beacons.lua": "beacons = {\n" + beacons + "}\n", "Radio.lua": "radio = {\n" + radio + "}\n",
	} {
		os.WriteFile(filepath.Join(land, name), []byte(strings.ReplaceAll(text, "\n", "\r\n")), 0o644)
	}
	return dir
}

func entry(id, kind, ident string, hz float64, p geo.Vec, dir float64) string {
	lat, lon := geo.Batumi.Geo(p)
	return fmt.Sprintf("\t{\n\t\tbeaconId = '%s';\n\t\ttype = BEACON_TYPE_%s;\n\t\tcallsign = '%s';\n\t\tfrequency = %f;\n\t\tchannel = 16;\n\t\tdirection = %f;\n\t\tpositionGeo = { latitude = %f, longitude = %f };\n\t};\n", id, kind, ident, hz, dir, lat, lon)
}

func TestAudit(t *testing.T) {
	f := geo.Batumi
	back := geo.AngDiff(f.Course, 180) // a localizer points at the aircraft
	text := entry("airfield22_0", "ILS_LOCALIZER", "ILU", 109.9e6, f.From("31", 300, 5), back) +
		entry("airfield22_1", "TACAN", "BTM", 977e6, f.Center(), 0) +
		entry("airfield22_2", "ILS_LOCALIZER", "XXX", 110.9e6, f.From("31", 300, 400), back)
	radio := "\t{\n\t\tradioId = 'airfield22_0';\n\t\tcallsign = {{[\"common\"] = {_(\"Elsewhere\"), \"Elsewhere\"}}};\n\t\tfrequency = {[UHF] = {MODULATIONTYPE_AM, 261000000.0}, [VHF_HI] = {MODULATIONTYPE_AM, 131000000.0}};\n\t};\n"
	l, err := readTerrains(fakeDcs(t, text, radio))
	if err != nil || len(l) != 1 || len(l[0].beacons) != 3 || len(l[0].towers) != 1 {
		t.Fatal(l, err)
	}
	for _, write := range []bool{false, true} {
		d := loaded(t)
		c := &comparison{data: d, name: "Caucase", write: write, at: map[string]int{}}
		c.localizers(l[0].beacons)
		c.beacons(l[0].beacons)
		c.towers(l[0].towers)
		got := map[string]bool{}
		for _, x := range c.found {
			if x.field == "Caucase|Batumi" {
				got[x.rule] = true
			}
		}
		if got["dcs ils 13"] == write || !got["dcs runway XXX"] || !got["dcs tower uhf"] || got["dcs tower vhf"] {
			t.Errorf("write %v: %v", write, got)
		}
		if s := d.rows[1].Ils["13"]; (s == "109.9") != write {
			t.Errorf("write %v: ILS %s", write, s)
		}
	}
}

// surveyed writes the log of a survey: what survey.lua gives if DCS has the runways of Ogma.
func surveyed(theatre string, l []*geo.Airfield) string {
	var b strings.Builder
	line := func(s string, args ...any) {
		fmt.Fprintf(&b, "2026-12-31 12:00:00.000 INFO    SCRIPTING (Main): OGMA-SURVEY|"+s+"\r\n", args...)
	}
	line("map|%s", theatre)
	for i, f := range l {
		lat, lon := f.Geo(f.Center())
		line("field|%d|%s|%.6f|%.6f|%.1f", i, f.Name, lat, lon, f.ElevFt*geo.Ft)
		for _, s := range f.Strips {
			aLat, aLon := s.Geo(geo.Vec{})
			bLat, bLon := s.Geo(s.From(s.RwyB, 0, 0))
			line("runway|%d|%s|%.6f|%.6f|%.6f|%.6f", i, strings.TrimRight(s.RwyB, "LRC"), bLat, bLon, aLat, aLon) // the other way round
		}
		pLat, pLon := f.Geo(f.Parking)
		line("parking|%d|%.6f|%.6f", i, pLat, pLon)
	}
	line("end")
	return b.String()
}

func on(m string) (l []*geo.Airfield) {
	for _, f := range geo.Fields {
		if f.Map == m {
			l = append(l, f)
		}
	}
	return l
}

func TestSurvey(t *testing.T) {
	d := loaded(t)
	_, l, err := readSurvey(surveyed("Syria", on("Syrie")))
	if err != nil {
		t.Fatal(err)
	}
	report, drafts := compareSurvey(d, "Syrie", l, nil)
	if len(report) != 1 || len(drafts) != 0 || !strings.Contains(report[0], "worst 0 m. Ends: median 0 m, worst 0 m") {
		t.Errorf("%d drafts\n%s", len(drafts), strings.Join(report, "\n"))
	}
	// A runway 60 m aside, one that Ogma does not have, and one that DCS does not have.
	hama := l[slices.IndexFunc(l, func(m *measured) bool { return m.name == "Hama" })]
	hama.runways[0].a[0] += 60 / 111132.0
	hama.runways[0].b[0] += 60 / 111132.0
	hama.runways = append(hama.runways, stretch{"18", [2]float64{35.13, 36.70}, [2]float64{35.11, 36.70}})
	l[0].runways = nil
	report, _ = compareSurvey(d, "Syrie", l, nil)
	for _, want := range []string{"Hama: runway 09/27, axis", "Hama: runway 18 missing", l[0].name + ": runway"} {
		if !slices.ContainsFunc(report, func(s string) bool { return strings.HasPrefix(s, want) }) {
			t.Errorf("%q not in\n%s", want, strings.Join(report, "\n"))
		}
	}
}

// An airfield taken out of Ogma is drafted again as it was: this is what the draft of a new one
// is worth.
func TestDraft(t *testing.T) {
	d := loaded(t)
	_, l, err := readSurvey(surveyed("Syria", on("Syrie")))
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range l {
		i := d.index("Syrie|" + m.name)
		want := d.rows[i]
		less := &data{rows: slices.Delete(slices.Clone(d.rows), i, i+1), fields: slices.Delete(slices.Clone(d.fields), i, i+1)}
		got := less.draft("Syrie", m, nil)
		if math.Abs(float64(got.Circuit-want.Circuit)) > 100 || got.Max != got.Circuit+1000 || len(got.Strips) != len(want.Strips) || math.Abs(got.MagVar-want.MagVar) > 1 || math.Abs(got.GridVar-want.GridVar) > 1 {
			t.Errorf("%s: pattern %d, %d; %d runways, %d; declination %.1f, %.1f; grid %.1f, %.1f", m.name, got.Circuit, want.Circuit,
				len(got.Strips)+1, len(want.Strips)+1, got.MagVar, want.MagVar, got.GridVar, want.GridVar)
		}
		b := append(append([]byte("["), line(got)...), ']')
		if _, err := geo.ReadRows(b); err != nil {
			t.Error(err)
		}
	}
}

func TestDraftParallel(t *testing.T) {
	d := loaded(t)
	m := &measured{id: "9", name: "New", lat: 35, lon: 36, runways: []stretch{
		{"27", [2]float64{35, 36.03}, [2]float64{35, 36}}, // to the west
		{"9", [2]float64{35.01, 36}, [2]float64{35.01, 36.02}},
	}}
	r := d.draft("Syrie", m, []tower{{id: "airfield9_0", mhz: map[string]float64{"vhf": 120.15}}})
	if r.Runways[0] != "09R" || r.Runways[1] != "27L" || r.Strips[0][4] != "09L" || r.Strips[0][5] != "27R" || r.A[1] != 36 || r.Vhf != "120.15" || r.Uhf != "" {
		t.Errorf("%s", line(r))
	}
}

func TestSurveyBad(t *testing.T) {
	for _, x := range []string{"", "OGMA-SURVEY|map|Syria\n", "OGMA-SURVEY|runway|1|09|1|2|3|4\nOGMA-SURVEY|end",
		"OGMA-SURVEY|field|1|A|x|2|3\nOGMA-SURVEY|end", "OGMA-SURVEY|field|1|A|NaN|2|3\nOGMA-SURVEY|end", "OGMA-SURVEY|hello\nOGMA-SURVEY|end"} {
		if _, _, err := readSurvey(x); err == nil {
			t.Errorf("accepted: %q", x)
		}
	}
}

// survey.lua in a fake mission: the log it writes is read back. It has not run in DCS here.
func TestSurveyLua(t *testing.T) {
	lua, err := exec.LookPath("lua5.1")
	if err != nil {
		t.Skip("lua5.1 missing")
	}
	out, err := exec.Command(lua, "testdata/dcs/survey.lua", "tools/airfields/survey.lua").CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	theatre, l, err := readSurvey(string(out))
	if err != nil || theatre != "Syria" || len(l) != 1 {
		t.Fatal(theatre, l, err, string(out))
	}
	m := l[0]
	if m.name != "Hama" || len(m.runways) != 1 || math.Abs(m.altM-300) > 0.1 || len(m.parking) != 2 {
		t.Fatalf("%+v", m)
	}
	// The fake runway goes to 090, 2000 m, centred on 35 N 36 E.
	if s := m.runways[0]; math.Abs(s.vector().Hdg()-90) > 0.5 || math.Abs(s.length()-2000) > 15 || s.a[1] > s.b[1] {
		t.Errorf("%+v: %.0f degrees, %.0f m", s, s.vector().Hdg(), s.length())
	}
	if m.parking[0] < 35.004 || m.parking[0] > 35.006 {
		t.Errorf("parking %v: not in the apron", m.parking)
	}
}
