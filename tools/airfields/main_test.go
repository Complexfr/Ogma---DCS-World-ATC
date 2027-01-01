package main

import (
	"bytes"
	"compress/gzip"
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
		"ils 13 110.4":     func(r *geo.Row) { r.Ils = map[string]string{"13": "110.4"} },
		"ils 13 110.3004":  func(r *geo.Row) { r.Ils = map[string]string{"13": "110.3004"} },
		"ils 13 110.305":   func(r *geo.Row) { r.Ils = map[string]string{"13": "110.305"} },
		"length 01L":       func(r *geo.Row) { r.Strips = [][]any{{41.61, 41.6, 41.61, 41.6, "01L", "19R"}} },
		"heading 09":       func(r *geo.Row) { r.Strips = [][]any{{41.61, 41.6, 41.63, 41.6, "09", "27"}} },
		"far 01":           func(r *geo.Row) { r.Strips = [][]any{{42.61, 41.6, 42.63, 41.6, "01", "19"}} },
		"opposite 01L/19L": func(r *geo.Row) { r.Strips = [][]any{{41.61, 41.6, 41.63, 41.6, "01L", "19L"}} },
		"ils 18":           func(r *geo.Row) { r.Ils = map[string]string{"18": "110.3"} },
		"nav n 205000":     func(r *geo.Row) { r.Nav = map[string]string{"n": "205000"} },
		"nav v 113.":       func(r *geo.Row) { r.Nav = map[string]string{"v": "113."} },
		"nav t 127X":       func(r *geo.Row) { r.Nav = map[string]string{"t": "127X"} },
		"nav ti":           func(r *geo.Row) { r.Nav = map[string]string{"ti": "ABC"} },
		"vhf 121.5":        func(r *geo.Row) { r.Vhf = "121.5" },
		"vhf 999":          func(r *geo.Row) { r.Vhf = "999" },
		"uhf 131.0":        func(r *geo.Row) { r.Uhf = "131.0" },
		"opposite 13/30":   func(r *geo.Row) { r.Runways = []string{"13", "30"} },
		"runway 31":        func(r *geo.Row) { r.Strips = [][]any{{41.0, 41.0, 41.1, 41.1, "13L", "31"}} },
		"order":            func(r *geo.Row) { r.Name = "Aaa" },
		"map":              func(r *geo.Row) { r.Map = "Lune" },
		"format":           func(r *geo.Row) { r.ElevFt++ },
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
		{Map: "Syrie", Name: "Hama", Origin: [2]float64{35.118, 36.711}, Names: []string{""}}, // empty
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
	var got [2][]byte
	for i := range got {
		if err := writeCharts(file, d.dcs); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(file)
		got[i] = b
		l, err := geo.ReadCharts(b)
		x, _ := json.Marshal(d.dcs)
		if y, _ := json.Marshal(l); err != nil || string(x) != string(y) {
			t.Fatal("the charts change", err)
		}
	}
	if !bytes.Equal(got[0], got[1]) {
		t.Error("not the same bytes")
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
	far := geo.FieldNamed("Caucase", "Kutaisi")
	text += strings.Replace(entry("airfield25_0", "VOR", "KTS", 113.6e6, geo.Batumi.Local(far.Lat, far.Lon), 0), "channel = 16;", "channel = 0;", 1)
	radio += "\t{\n\t\tradioId = 'airfield99_0';\n\t\tcallsign = {{[\"common\"] = {_(\"Henderson\"), \"Henderson\"}}};\n\t\tfrequency = {[VHF_HI] = {MODULATIONTYPE_AM, 125100000.0}};\n\t};\n"
	l, err := readTerrains(fakeDcs(t, text, radio))
	if err != nil || len(l) != 1 || len(l[0].beacons) != 4 || len(l[0].towers) != 2 {
		t.Fatal(l, err)
	}
	for _, write := range []bool{false, true} {
		d := loaded(t)
		d.rows[1].Nav["v"], d.rows[1].Nav["vi"] = "113.6", "KTS" // the beacon of another airfield of the map
		c := &comparison{data: d, name: "Caucase", write: write, at: map[string]int{}}
		c.localizers(l[0].beacons)
		c.beacons(l[0].beacons)
		c.towers(l[0].towers)
		got := map[string]bool{}
		for _, x := range c.found {
			if x.field == "Caucase|Batumi" {
				got[x.rule] = true
			}
			if x.rule == "dcs tower Henderson 125.1" {
				got["lost"] = true
			}
		}
		if got["dcs ils 13 109.9, 110.3"] == write {
			t.Errorf("write %v: %v", write, got)
		}
		for _, want := range []string{"dcs runway XXX 110.9 at 41.603 41.617", "dcs tower uhf 261, 260.0", "dcs nav v 113.6", "lost"} {
			if !got[want] {
				t.Errorf("write %v: %s not in %v", write, want, got)
			}
		}
		if s := d.rows[1].Ils["13"]; (s == "109.9") != write {
			t.Errorf("write %v: ILS %s", write, s)
		}
	}
}

// Two towers with each other's frequency: the frequency cannot tell which one is which.
func TestAuditSwapped(t *testing.T) {
	d := loaded(t)
	a, b := d.index("Nevada|Henderson Executive"), d.index("Nevada|Laughlin")
	l := []tower{{name: "Henderson", mhz: map[string]float64{"vhf": 125.1}}, {name: "Bullhead", mhz: map[string]float64{"vhf": 123.9}}, {name: "Elsewhere", mhz: map[string]float64{"vhf": 125.1}}}
	for _, want := range []int{1, 3} {
		c := &comparison{data: d, name: "Nevada", at: map[string]int{}}
		if c.towers(l); len(c.found) != want || c.found[want-1].rule != "dcs tower Elsewhere 125.1" {
			t.Errorf("%d: %v", want, c.found)
		}
		d.rows[a].Vhf, d.rows[b].Vhf = d.rows[b].Vhf, d.rows[a].Vhf
	}
}

// The names of the towers lead to airfields that exist.
func TestCodes(t *testing.T) {
	d := loaded(t)
	for k, name := range codes {
		if m, _, _ := strings.Cut(k, "|"); d.index(m+"|"+name) < 0 {
			t.Error(k, name)
		}
	}
}

func TestGives(t *testing.T) {
	b := beacon{kind: "VOR", ident: "LAS", hz: 116.9e6}
	for _, c := range []struct {
		v, ident string
		want     bool
	}{{"116.9", "LAS", true}, {"116.90", "LAS", true}, {"116", ".9LAS", false}, {"116 .9", "LAS", false}, {"116.9", "LAX", false}, {"117.9", "LAS", false}} {
		if gives(b, "v", c.v, c.ident) != c.want {
			t.Error(c)
		}
	}
	if x := (beacon{kind: "TACAN", ident: "LAS", channel: "116X"}); !gives(x, "t", "116X", "LAS") || gives(x, "t", "116Y", "LAS") || gives(x, "v", "116", "LAS") {
		t.Error("TACAN")
	}
}

// Two localizers on the same runway, with two frequencies: nothing is copied, and both are said.
func TestAuditDoubt(t *testing.T) {
	f := geo.Batumi
	back := geo.AngDiff(f.Course, 180)
	l := readBeacons("\n" + entry("airfield22_0", "ILS_LOCALIZER", "AAA", 109.9e6, f.From("31", 300, 5), back) +
		entry("airfield22_1", "ILS_LOCALIZER", "BBB", 111.1e6, f.From("31", 300, 9), back))
	d := loaded(t)
	c := &comparison{data: d, name: "Caucase", write: true, at: map[string]int{}}
	c.localizers(l)
	if len(l) != 2 || d.rows[1].Ils["13"] != "110.3" || !slices.ContainsFunc(c.found, func(x finding) bool { return x.rule == "dcs ils 13 or 111.1" }) {
		t.Error(len(l), d.rows[1].Ils, c.found)
	}
}

// A folder where DCS is not: this is not "nothing new".
func TestAuditNowhere(t *testing.T) {
	for dir, want := range map[string]string{t.TempDir(): "no map of DCS", fakeDcs(t, "", ""): "0 towers and 0 beacons"} {
		if err := audit(loaded(t), dir, false); err == nil || !strings.Contains(err.Error(), want) {
			t.Error(err)
		}
	}
}

// What a file says and Ogma would not write back is an error, not a silence.
func TestWhole(t *testing.T) {
	d := loaded(t)
	if err := whole(d.text, d.rows); err != nil {
		t.Error(err)
	}
	batumi := string(line(d.rows[1]))
	for _, bad := range []string{
		"[" + batumi + "]\n[" + batumi + "]",
		"[" + strings.Replace(batumi, `"a":[`, `"a":[1,`, 1) + "]",
		"[" + strings.Replace(batumi, `"m":`, `"new":1,"m":`, 1) + "]",
		"[" + strings.Replace(batumi, `"m":`, `"f":"118.15","m":`, 1) + "]", // twice: the last one would win
	} {
		rows, err := geo.ReadRows([]byte(bad))
		if err == nil {
			err = whole([]byte(bad), rows)
		}
		if err == nil {
			t.Errorf("accepted: %.80s", bad)
		}
	}
	if err := whole([]byte(`{"m":"A","il":{},"p":[],"i":""}`), geo.Row{Map: "A"}); err != nil {
		t.Error("empty fields:", err)
	}
}

// A chart that Ogma would not write back stops everything: another change would lose it.
func TestWholeCharts(t *testing.T) {
	d := loaded(t)
	zip := func(text string) []byte {
		var b bytes.Buffer
		z := gzip.NewWriter(&b)
		z.Write([]byte(text))
		z.Close()
		return b.Bytes()
	}
	i := slices.IndexFunc(d.dcs, func(c *geo.Chart) bool { return len(c.Holds) > 0 })
	text, _ := json.Marshal(d.dcs[i : i+1])
	for _, x := range []struct {
		text string
		want bool
	}{{string(text), true}, {strings.Replace(string(text), `"o":[`, `"o":[1,`, 1), false}, {strings.Replace(string(text), `"h":[[`, `"h":[["A",1,2,"",5],[`, 1), false}} {
		l, err := geo.ReadCharts(zip(x.text))
		if err == nil {
			err = wholeCharts(zip(x.text), l)
		}
		if (err == nil) != x.want {
			t.Errorf("%v: %.80s", err, x.text)
		}
	}
}

// Writing a file touches no other one, and leaves nothing behind.
func TestStore(t *testing.T) {
	dir := t.TempDir()
	other := filepath.Join(dir, "f.json.new")
	os.WriteFile(other, []byte("mine"), 0o644)
	if err := store(filepath.Join(dir, "f.json"), []byte("x")); err != nil {
		t.Fatal(err)
	}
	os.Mkdir(filepath.Join(dir, "d"), 0o755)
	if store(filepath.Join(dir, "d"), nil) == nil { // a folder is there
		t.Error("accepted")
	}
	l, _ := os.ReadDir(dir)
	if b, _ := os.ReadFile(other); string(b) != "mine" || len(l) != 3 {
		t.Error(string(b), l)
	}
}

// An airfield without a chart gets an empty one, which is read back but refused until it is filled in.
func TestChartNew(t *testing.T) {
	d := loaded(t)
	file := filepath.Join(t.TempDir(), "f.json")
	if c, _ := d.chart("Normandie|Lympne"); c != nil {
		t.Fatal("it has a chart")
	}
	if err := run("chart", []string{"Normandie|Lympne", "-o", file}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(file)
	c, err := geo.ReadChart(b)
	if err != nil || broken(d, c) != "no segment" {
		t.Fatal(err, string(b))
	}
	// The model of the skill, with the option after the name of the file.
	c.Nodes, c.Names, c.Edges, c.Holds = []float64{0, 100, 300, 100}, []string{"", "A"}, []int{0, 1, 1}, [][4]any{{"A", 0.0, 90.0, ""}}
	if why := broken(d, c); why != "" {
		t.Error(why)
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

// An error of DCS on an airfield says nothing about its runways.
func TestSurveyFailed(t *testing.T) {
	d := loaded(t)
	log := surveyed("Syria", on("Syrie"))
	var out []string
	id := ""
	for _, x := range strings.Split(log, "\r\n") {
		if strings.Contains(x, "|Hama|") {
			id = strings.Split(x, "|")[2]
			out = append(out, x, "OGMA-SURVEY|error|"+id+"|Hama|could not read runways")
			continue
		}
		if id == "" || !strings.Contains(x, "runway|"+id+"|") && !strings.Contains(x, "parking|"+id+"|") {
			out = append(out, x)
		}
	}
	for _, text := range []string{strings.Join(out, "\n"), "OGMA-SURVEY|map|Syria\nOGMA-SURVEY|error|7|Hama|no position\nOGMA-SURVEY|end"} {
		_, l, err := readSurvey(text)
		if err != nil {
			t.Fatal(err)
		}
		report, drafts := compareSurvey(d, "Syrie", l, nil)
		if len(drafts) > 0 || slices.ContainsFunc(report, func(s string) bool { return strings.HasPrefix(s, "Hama") }) {
			t.Error(drafts, report)
		}
		file := filepath.Join(t.TempDir(), "dcs.log")
		os.WriteFile(file, []byte(text), 0o644)
		if err := survey(d, file, ""); err == nil || !strings.Contains(err.Error(), "1 airfields not measured") {
			t.Error(err)
		}
	}
}

func TestSurveyBad(t *testing.T) {
	good := "OGMA-SURVEY|map|Syria\nOGMA-SURVEY|field|1|A|1|2|3\nOGMA-SURVEY|end\n"
	if _, _, err := readSurvey(good + good); err != nil {
		t.Error(err)
	}
	if _, _, err := readSurvey(good + "OGMA-SURVEY|map|Syria\n"); err == nil {
		t.Error("the survey before the last one, which stopped, is used in silence")
	}
	for _, x := range []string{"", "OGMA-SURVEY|map|Syria\n", "OGMA-SURVEY|runway|1|09|1|2|3|4\nOGMA-SURVEY|end",
		"OGMA-SURVEY|field|1|A|x|2|3\nOGMA-SURVEY|end", "OGMA-SURVEY|field|1|A|NaN|2|3\nOGMA-SURVEY|end", "OGMA-SURVEY|hello\nOGMA-SURVEY|end", "OGMA-SURVEY|error|Hama|no runways\nOGMA-SURVEY|end"} {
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
	if err != nil || theatre != "Syria" || len(l) != 3 || l[0].failed || !l[1].failed || !l[2].failed {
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
