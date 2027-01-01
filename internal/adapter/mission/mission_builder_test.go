package mission

import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"ogma/internal/domain/atc/tactical"
	"ogma/internal/domain/geo"
	"ogma/internal/testkit"
)

func fullAsk(m, from string) Ask {
	return Ask{Name: "Essai", Map: m, From: from, Plane: "FA-18C_hornet", Side: "blue", Seats: 2, Start: "froid", Date: "2016-06-21", Time: "09:30", Cloud: "Preset13", Base: 5000, Temp: 18, QNH: 1009,
		Wind: [3]MizWind{{270, 10}, {280, 20}, {290, 45}}, Turb: 5, Vis: 60, Arr: 2, Dep: 2, Loc: 1, Every: 4, Kind: "mixte", Foes: 3, Foe: "MiG-29S", Skill: "High", FoeAz: -1, FoeArmed: true, FoeAlt: 24000,
		Awacs: true, Tanker: "KC135MPRS", TankCh: 25, Range: true, NoFly: true, NfAz: -1, NfTop: 10000, Alt: 12000, Dist: 20, Az: -1}
}

func fr(s string) string { return s }

// Map names are the ones DCS gives Ogma in flight.
func TestCreateTheatres(t *testing.T) {
	for n, m := range MizAll().Maps {
		if geo.MapOf(m.Theatre) != n {
			t.Errorf("%s : %q", n, m.Theatre)
		}
	}
}

// The projection must match the DCS positions.
func TestCreateProjection(t *testing.T) {
	for n, m := range MizAll().Maps {
		for f, g := range m.Air {
			a := geo.FieldNamed(n, f)
			x, y := m.project(a.Geo(geo.DirVec(a.Course).Mul(a.Length / 2)))
			if d := math.Hypot(x-g.X, y-g.Y); d > 3500 {
				t.Errorf("%s, %s : %.0f m", n, f, d)
			}
		}
	}
}

// Every airfield on every map gives a mission, with every start type.
func TestCreateEverywhere(t *testing.T) {
	out := os.Getenv("OGMA_MIZ")
	n := 0
	for m, d := range MizAll().Maps {
		for f, g := range d.Air {
			q := fullAsk(m, f)
			q.Start = mizStarts[n%4]
			n++
			b, brief, _, err := Make(q, fr)
			if err != nil {
				if len(g.P) > 12 && !strings.Contains(err.Error(), "places") {
					t.Errorf("%s, %s : %v", m, f, err)
				}
				q.Start = "piste"
				if b, brief, _, err = Make(q, fr); err != nil {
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
	t.Log(n, "airfields")
}

// Two aircraft never share a spot, and each one fits in its own.
func TestCreateParking(t *testing.T) {
	q := fullAsk("Caucase", "Batumi")
	q.Seats, q.Dep, q.Loc = 4, 3, 1
	b, _, _, err := Make(q, fr)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, l := range strings.Split(testkit.MizPart(t, b, "mission"), "\n") {
		if s := strings.TrimSpace(l); strings.HasPrefix(s, `["parking"]`) {
			if seen[s] {
				t.Error("spot taken twice:", s)
			}
			seen[s] = true
		}
	}
	if len(seen) < 7 {
		t.Error("slots:", len(seen))
	}
}

func TestCreateCarrier(t *testing.T) {
	for _, x := range [][2]string{{"Caucase", "Batumi"}, {"Caucase", "Tbilisi"}, {"Syrie", "Akrotiri"}, {"Kola", "Kirkenes"}, {"Sinaï", "Ramat David"}, {"Golfe Persique", "Khasab"}, {"Normandie", "Bazenville"}} {
		if geo.FieldNamed(x[0], x[1]) == nil {
			t.Error("airfield missing", x)
			continue
		}
		q := fullAsk(x[0], x[1])
		q.Boat, q.Start = "Stennis", "bateau"
		_, brief, _, err := Make(q, fr)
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
	if _, _, _, err := Make(q, fr); err == nil {
		t.Error("carrier in the desert")
	}
}

// Whatever the mission contains, Ogma must read back: zones and radio channels.
func TestCreateReadBack(t *testing.T) {
	b, brief, notes, err := Make(fullAsk("Caucase", "Batumi"), fr)
	if err != nil {
		t.Fatal(err)
	}
	t.Log(brief, notes)
	s := testkit.MizPart(t, b, "mission")
	for _, w := range []string{`"Range"`, `"No fly Alpha below 10000 ft"`, `"Magic11"`, `"Batumi Tower"`} {
		if !strings.Contains(s, w) {
			t.Error("missing:", w)
		}
	}
	if l, top, r, ok := tactical.AreaKind("No fly Alpha below 10000 ft"); !ok || r || top != 10000 || l != "Alpha" {
		t.Error(l, top, r, ok)
	}
	q := fullAsk("Irak", "Balad")
	if _, _, _, err := Make(q, fr); err == nil {
		t.Error("Iraq accepted")
	}
}

// Every flyable aircraft gives a mission, alone or with eight players.
func TestCreatePlanes(t *testing.T) {
	for _, p := range MizAll().Planes {
		if !p.Fly {
			continue
		}
		for _, kind := range []string{"mixte", "transport", "chasse", "helico", "ancien"} {
			q := fullAsk("Caucase", "Kutaisi")
			q.Plane, q.Kind, q.Seats, q.Start = p.ID, kind, 8, "piste"
			q.Side = map[bool]string{true: "red", false: "blue"}[strings.HasPrefix(p.ID, "Su")]
			_, brief, _, err := Make(q, fr)
			if err != nil || strings.Contains(brief, "%!") {
				t.Error(p.ID, kind, err)
			}
		}
	}
	for n, arms := range mizFoes {
		q := fullAsk("Caucase", "Kutaisi")
		q.Foe, q.FoeCum = n, true
		b, _, _, err := Make(q, fr)
		if err != nil || MizAll().Plane(n) == nil {
			t.Error(n, err)
			continue
		}
		for _, c := range arms {
			if !strings.Contains(testkit.MizPart(t, b, "mission"), c) {
				t.Error(n, c)
			}
		}
	}
}

// A mission to host: multiplayer slots only, one aircraft per player.
func TestCreateHosted(t *testing.T) {
	q := fullAsk("Caucase", "Kutaisi")
	q.Seats, q.Mates = 5, []string{"", "F-16C_50", "UH-1H", "F-16C_50"}
	b, brief, _, err := Make(q, fr)
	if err != nil {
		t.Fatal(err)
	}
	m := testkit.MizPart(t, b, "mission")
	if n := strings.Count(m, `"Client"`); n != 5 || strings.Contains(m, `"Player"`) {
		t.Error("slots:", n)
	}
	if !strings.Contains(brief, "Places : Colt 1-1 … 2 (F/A-18C Hornet), Colt 2-1 (F-16C Viper), Colt 3-1 (UH-1H), Colt 4-1 (F-16C Viper)") {
		t.Error(brief)
	}
	// Alone, but hosted; then alone on their own PC.
	q = fullAsk("Caucase", "Kutaisi")
	for host, want := range map[bool]string{true: `"Client"`, false: `"Player"`} {
		q.Seats, q.Host = 1, host
		if b, _, _, err = Make(q, fr); err != nil || strings.Count(testkit.MizPart(t, b, "mission"), want) != 1 {
			t.Error(host, err)
		}
	}
	// On the deck, each has their own spot; the land-based aircraft starts from the airfield.
	q.Seats, q.Mates, q.Boat, q.Start = 7, []string{"", "", "", "", "F-14B", "F-16C_50"}, "Stennis", "bateau"
	b, _, notes, err := Make(q, fr)
	if err != nil || len(notes) == 0 || !strings.Contains(strings.Join(notes, " "), "F-16C") {
		t.Fatal(notes, err)
	}
	m = testkit.MizPart(t, b, "mission")
	if strings.Count(m, `["helipadId"]`) != 3 {
		t.Error("deck starts:", strings.Count(m, `["helipadId"]`))
	}
}

// Continuous traffic, twelve hours in a fake DCS: it never stops and never exceeds
// the requested number of aircraft.
func TestCreateFlow(t *testing.T) {
	lua, err := exec.LookPath("lua5.1")
	if err != nil {
		t.Skip("lua5.1 missing")
	}
	for _, x := range [][2]string{{"Caucase", "Batumi"}, {"Nevada", "Nellis"}, {"Syrie", "Incirlik"}, {"Kola", "Bodo"}} {
		q := fullAsk(x[0], x[1])
		q.Flow, q.Every, q.Most = true, 3, 6
		b, brief, notes, err := Make(q, fr)
		if err != nil || !strings.Contains(brief, "Trafic : continu, un mouvement toutes les 3 minutes, 6 avions au plus") {
			t.Fatal(x, err, brief)
		}
		m := testkit.MizPart(t, b, "mission")
		if strings.Contains(m, `= "Arrival`) || !strings.Contains(m, `"triggerStart"`) || strings.Count(m, `= "SetUnlimitedFuel"`) != 2 {
			t.Error(x, "mission", notes)
		}
		f := filepath.Join(t.TempDir(), "d.lua")
		// DCS runs the action; its editor writes the action again from the text of the rule. Both need the script itself.
		os.WriteFile(f, []byte(m+`
local said
a_do_script = function(s) said = s end
assert(loadstring(mission.trig.actions[1]))()
assert(said == mission.trigrules[1].actions[1].text, "the rule and the action differ")
assert(loadstring(said))
io.write(said)`), 0o644)
		src, err := exec.Command(lua, f).CombinedOutput()
		if err != nil {
			t.Fatal(string(src))
		}
		os.WriteFile(f, src, 0o644)
		out, err := exec.Command(lua, testkit.Path("testdata/dcs/traffic.lua"), f).CombinedOutput()
		if err != nil {
			t.Fatal(x, string(out))
		}
		var arr, dep, loc, most, bad int
		fmt.Sscan(string(out), &arr, &dep, &loc, &most, &bad)
		t.Log(x, arr, dep, loc, most, bad)
		if arr < 60 || dep < 40 || loc < 5 || most != 6 || bad != 0 {
			t.Error(x, string(out))
		}
	}
}
