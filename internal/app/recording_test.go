package app

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"ogma/internal/adapter/store"
	"ogma/internal/app/logs"
	"ogma/internal/domain/analysis"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/sim"
	"ogma/internal/domain/station"
)

// recFlight makes a pilot fly and talk in the App, in accelerated time.
type recFlight struct {
	a   *App
	s   *sim.Sim
	now time.Time
}

func newRecFlight(t *testing.T) *recFlight {
	r := &recFlight{a: flownApp(t), now: time.Now()}
	r.a.E.Now = func() time.Time { return r.now }
	r.a.E.Slips, r.a.E.Relief = false, false
	r.a.E.WindDir, r.a.E.WindKt, r.a.E.WindOK = 290, 6, true
	r.a.E.QNH = 1013
	r.a.Plane = "F-16C_50"
	r.s = sim.New(geo.Batumi)
	return r
}

func (r *recFlight) run(sec float64) {
	for i := 0; i < int(sec*4); i++ {
		r.now = r.now.Add(250 * time.Millisecond)
		r.s.Step(0.25, r.a.Own())
		r.s.Feed(r.a.E, r.now)
		if r.now.Sub(r.now.Truncate(time.Second)) < 250*time.Millisecond {
			r.a.E.Tick()
			r.a.Recorder.RecTick(r.now)
		}
	}
}

func TestRerun(t *testing.T) {
	r := newRecFlight(t)
	r.run(5)
	for _, x := range []struct {
		wait float64
		say  string
	}{
		{0, "Batumi Ground, Colt 1-1, request taxi"},
		{240, "Batumi Tower, Colt 1-1, ready for departure"},
		{60, "purple bananas everywhere"},
		{160, "Colt 1-1, downwind, full stop"},
		{200, "Batumi Ground, Colt 1-1, runway vacated, request taxi to parking"},
	} {
		r.run(x.wait)
		r.a.Voices.Hear(x.say, "")
	}
	r.run(5)
	r.a.Session.RecSave()
	id := r.a.Session.Recd.Id
	ev, err := logs.ReadRec(logs.RecPath(r.a.Dir, id))
	if err != nil {
		t.Fatal(err)
	}
	st, _ := os.Stat(logs.RecPath(r.a.Dir, id))
	old := logs.Flown(ev)
	if len(old.Msgs) != 5 || old.Msgs[0].Kind != logs.GotOK || old.Msgs[2].Kind != logs.GotLost {
		t.Fatalf("%+v", old)
	}
	res := logs.Rerun(ev)
	rep := res.Against(old)
	t.Log(len(ev), "events,", st.Size(), "bytes,", rep.Same, "identical,", len(old.Auto), "unprompted messages")
	for _, d := range rep.Diffs {
		t.Errorf("%s | %s\n  flight %s\n  replay %s", d.Verdict, d.Said, d.Old, d.New)
	}

	// A previous version that answered worse, or better.
	worse := res
	worse.Version, worse.Msgs = "0.1.0", append([]logs.RecMsg{}, res.Msgs...)
	worse.Msgs[0].Got, worse.Msgs[0].Kind = []string{"Colt 1-1, say again."}, logs.GotLost
	worse.Msgs[2].Got, worse.Msgs[2].Kind = []string{"Colt 1-1, roger."}, logs.GotOK
	b, _ := json.Marshal(logs.RecReport{Result: worse})
	os.WriteFile(logs.RerunPath(r.a.Dir, id), b, 0o644)
	if !logs.RerunNeeded(r.a.Dir, "") || logs.RerunNeeded(r.a.Dir, id) {
		t.Error("rerunNeeded")
	}
	logs.RerunAll(r.a.Dir, "")
	got, ok := logs.ReadRerun(logs.RerunPath(r.a.Dir, id))
	if !ok || got.Before != "0.1.0" || len(got.Diffs) != 2 || got.Diffs[0].Verdict != "mieux" || got.Diffs[1].Verdict != "moins bien" {
		t.Errorf("%+v", got.Diffs)
	}
	if s := r.a.Recorder.RerunSum(); !strings.Contains(s, "Mieux compris : 1. Moins bien compris : 1.") {
		t.Error(s)
	}
	if logs.RerunNeeded(r.a.Dir, "") {
		t.Error("still to replay")
	}
}

// The recording keeps when the pilot began to speak, and what another program had understood.
func TestRecordedStart(t *testing.T) {
	r := newRecFlight(t)
	r.run(5)
	r.a.Voices.Hear("Batumi Ground, Colt 1-1, request taxi", "")
	r.a.Under(func() {
		r.a.E.Began, r.a.E.Read = r.now.Add(-1500*time.Millisecond), &desk.Reading{Act: nlu.Answer, Sure: true}
		r.a.Recorder.RecSaid("sounds great", nil, false)
		r.a.Session.RecSave()
	})
	ev, err := logs.ReadRec(logs.RecPath(r.a.Dir, r.a.Session.Recd.Id))
	if err != nil {
		t.Fatal(err)
	}
	var l []logs.RecEvent
	for _, x := range ev {
		if x.K == "m" {
			l = append(l, x)
		}
	}
	if len(l) != 2 || l[0].Ago != 0 || l[0].Read != nil || l[1].Ago != 1.5 || l[1].Read == nil || *l[1].Read != (logs.RecRead{Act: nlu.Answer, Sure: true}) {
		t.Errorf("%+v", l)
	}
}

// The helicopter of a mod stays one when its flight is replayed.
func TestRerunHelicopter(t *testing.T) {
	r := newRecFlight(t)
	r.a.Plane, r.s.Own.Typ, r.s.Own.Heli = "New helo", "New helo", true
	r.run(5)
	r.a.Voices.Hear("Batumi Tower, Colt 1-1, ready for departure", "")
	r.run(5)
	r.a.Session.RecSave()
	ev, err := logs.ReadRec(logs.RecPath(r.a.Dir, r.a.Session.Recd.Id))
	if err != nil {
		t.Fatal(err)
	}
	old := logs.Flown(ev)
	if len(old.Msgs) != 1 || !strings.Contains(strings.Join(old.Msgs[0].Got, " "), "from present position") {
		t.Fatalf("%+v", old.Msgs)
	}
	if rep := logs.Rerun(ev).Against(old); len(rep.Diffs) != 0 {
		t.Errorf("%+v", rep.Diffs)
	}
}

// oldRec rebuilds a recording from a flight older than 0.38.0: its track and its
// transcript. Frequencies are deduced from the answers.
func oldRec(f *analysis.Flight, r *analysis.Trail) []logs.RecEvent {
	first, _ := logs.NearestOn(r.Map, r.Own[0][1], r.Own[0][2])
	sec := func(s string) float64 {
		t, _ := time.Parse("15:04:05", s)
		z, _ := time.Parse("15:04:05", r.T0)
		return t.Sub(z).Seconds()
	}
	call := "Colt 1-1"
	for _, x := range f.Lines {
		if x.Who == "atc" && !strings.HasPrefix(x.Text, "All") {
			call, _, _ = strings.Cut(x.Text, ",")
			break
		}
	}
	env := &logs.RecEnv{V: "avant", T0: r.T0, Map: r.Map, Field: first.Name, Theatre: geo.Theatre{Map: r.Map, Sure: true}, Call: call, QNH: 1013, WindOK: true, Sees: true}
	l := []logs.RecEvent{}
	at := func(t float64) *geo.Airfield {
		b := first
		for _, p := range r.Own {
			if p[0] <= t {
				b, _ = logs.NearestOn(r.Map, p[1], p[2])
			}
		}
		return b
	}
	plane := func(k, id, typ string, t, lat, lon, alt float64) logs.RecEvent {
		b, d := logs.NearestOn(r.Map, lat, lon)
		g := 0.0
		if d < 3000 && alt-b.ElevFt < 60 { // the airfield elevation is approximate
			g = 1
		}
		return logs.RecEvent{K: k, T: t, ID: id, Type: typ, P: []float64{lat, lon, alt * geo.Ft, g}}
	}
	for i, p := range r.Own {
		end := p[0] + 1
		if i+1 < len(r.Own) {
			end = r.Own[i+1][0]
		}
		for t := p[0]; t < end; t++ {
			k := 0.0
			q := p
			if i+1 < len(r.Own) {
				q = r.Own[i+1]
				k = (t - p[0]) / (end - p[0])
			}
			l = append(l, plane("o", "own", f.Plane, t, p[1]+(q[1]-p[1])*k, p[2]+(q[2]-p[2])*k, p[3]+(q[3]-p[3])*k))
		}
	}
	for id, m := range r.Oth {
		for i, p := range m.P {
			end := p[0] + 5
			if i+1 < len(m.P) {
				end = math.Min(end, m.P[i+1][0])
			}
			for t := p[0]; t < end; t++ {
				l = append(l, plane("a", id, m.Type, t, p[1], p[2], p[3]))
			}
		}
	}
	svc, name := station.Ground, ""
	for i, x := range f.Lines {
		t := math.Max(sec(x.Time), 1)
		switch x.Who {
		case "atc":
			l = append(l, logs.RecEvent{K: "r", T: t + 0.2, Text: x.Text})
		case "moi":
			fd := at(t)
			for _, y := range f.Lines[i+1 : min(i+2, len(f.Lines))] {
				for s, n := range station.Names {
					if a, _, ok := strings.Cut(y.Text, " "+n+","); ok && y.Who == "atc" {
						svc, name = s, a[strings.LastIndex(a, ", ")+2:]
					}
				}
			}
			if g := geo.FieldNamed(r.Map, name); g != nil {
				fd = g
			}
			hz := fd.Freqs(svc)
			if station.EnRoute(svc) {
				hz = geo.ZoneOf[fd].Freqs(svc)
			}
			l = append(l, logs.RecEvent{K: "m", T: t + 0.1, Text: x.Text, F: hz, On: true})
		}
	}
	sort.SliceStable(l, func(i, j int) bool { return l[i].T < l[j].T })
	return append([]logs.RecEvent{{K: "env", Env: env}}, l...)
}

// TestRecordedFlights replays the real flights kept outside the repository: OGMA_FLIGHTS=folder.
// A flight already replayed by another version is compared with it.
func TestRecordedFlights(t *testing.T) {
	dir := os.Getenv("OGMA_FLIGHTS")
	if dir == "" {
		t.Skip("OGMA_FLIGHTS missing")
	}
	name := func(id, ext string) string { // recordings made up to 0.47.1 have their old names
		if f := filepath.Join(dir, id+store.OldExts[ext]); store.Exists(f) {
			return f
		}
		return filepath.Join(dir, id+ext)
	}
	l, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	sort.Strings(l)
	for _, f := range l {
		id := strings.TrimSuffix(filepath.Base(f), ".json")
		ev, err := logs.ReadRec(name(id, ".rec"))
		if err != nil {
			var fl analysis.Flight
			var tr analysis.Trail
			b, _ := os.ReadFile(f)
			c, err := os.ReadFile(name(id, ".trail"))
			if err != nil || json.Unmarshal(b, &fl) != nil || json.Unmarshal(c, &tr) != nil {
				t.Log(id, ": no track")
				continue
			}
			ev = oldRec(&fl, &tr)
		}
		res := logs.Rerun(ev)
		base := logs.Flown(ev)
		if r, ok := logs.ReadRerun(name(id, ".rerun")); ok {
			base = r.Result
		}
		rep := res.Against(base)
		t.Logf("%s: %d messages, %d identical, compared with %s", id, len(res.Msgs), rep.Same, base.Version)
		for i, x := range res.Auto {
			t.Logf("  unprompted at %d s: %s", res.When[i], x)
		}
		for _, d := range rep.Diffs {
			if d.Said == "" {
				continue
			}
			t.Logf("  %s s [%s] %s\n      before %s\n      after  %s", strconv.Itoa(int(d.T)), d.Verdict, d.Said, d.Old, d.New)
			if d.Verdict == "moins bien" && base.Version != "avant" {
				t.Errorf("understood less well: %s", d.Said)
			}
		}
		if os.Getenv("OGMA_WRITE") != "" {
			b, _ := json.Marshal(logs.RecReport{Result: res})
			os.WriteFile(name(id, ".rerun"), b, 0o644)
		}
	}
}
