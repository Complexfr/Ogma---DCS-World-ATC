package main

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
)

// recFlight makes a pilot fly and talk in the App, in accelerated time.
type recFlight struct {
	a   *App
	s   *Sim
	now time.Time
}

func newRecFlight(t *testing.T) *recFlight {
	r := &recFlight{a: flownApp(t), now: time.Now()}
	r.a.e.Now = func() time.Time { return r.now }
	r.a.e.Slips, r.a.e.Relief = false, false
	r.a.e.WindDir, r.a.e.WindKt, r.a.e.WindOK = 290, 6, true
	r.a.e.QNH = 1013
	r.a.plane = "F-16C_50"
	r.s = newSim(batumi)
	return r
}

func (r *recFlight) run(sec float64) {
	for i := 0; i < int(sec*4); i++ {
		r.now = r.now.Add(250 * time.Millisecond)
		r.s.Step(0.25, r.a.own())
		r.s.Feed(r.a.e, r.now)
		if r.now.Sub(r.now.Truncate(time.Second)) < 250*time.Millisecond {
			r.a.e.Tick()
			r.a.recTick(r.now)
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
		r.a.hear(x.say, "")
	}
	r.run(5)
	r.a.recSave()
	id := r.a.recd.id
	ev, err := readRec(recPath(r.a.dir, id))
	if err != nil {
		t.Fatal(err)
	}
	st, _ := os.Stat(recPath(r.a.dir, id))
	old := flown(ev)
	if len(old.Msgs) != 5 || old.Msgs[0].Kind != gotOK || old.Msgs[2].Kind != gotLost {
		t.Fatalf("%+v", old)
	}
	res := rerun(ev)
	rep := res.against(old)
	t.Log(len(ev), "events,", st.Size(), "bytes,", rep.Same, "identical,", len(old.Auto), "unprompted messages")
	for _, d := range rep.Diffs {
		t.Errorf("%s | %s\n  flight %s\n  replay %s", d.Verdict, d.Said, d.Old, d.New)
	}

	// A previous version that answered worse, or better.
	worse := res
	worse.Version, worse.Msgs = "0.1.0", append([]recMsg{}, res.Msgs...)
	worse.Msgs[0].Got, worse.Msgs[0].Kind = []string{"Colt 1-1, say again."}, gotLost
	worse.Msgs[2].Got, worse.Msgs[2].Kind = []string{"Colt 1-1, roger."}, gotOK
	b, _ := json.Marshal(recReport{Result: worse})
	os.WriteFile(rerunPath(r.a.dir, id), b, 0o644)
	if !rerunNeeded(r.a.dir, "") || rerunNeeded(r.a.dir, id) {
		t.Error("rerunNeeded")
	}
	rerunAll(r.a.dir, "")
	got, ok := readRerun(rerunPath(r.a.dir, id))
	if !ok || got.Before != "0.1.0" || len(got.Diffs) != 2 || got.Diffs[0].Verdict != "mieux" || got.Diffs[1].Verdict != "moins bien" {
		t.Errorf("%+v", got.Diffs)
	}
	if s := r.a.rerunSum(); !strings.Contains(s, "Mieux compris : 1. Moins bien compris : 1.") {
		t.Error(s)
	}
	if rerunNeeded(r.a.dir, "") {
		t.Error("still to replay")
	}
}

// oldRec rebuilds a recording from a flight older than 0.38.0: its track and its
// transcript. Frequencies are deduced from the answers.
func oldRec(f *Flight, r *Trail) []recEvent {
	first, _ := nearestOn(r.Map, r.Own[0][1], r.Own[0][2])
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
	env := &recEnv{V: "avant", T0: r.T0, Map: r.Map, Field: first.Name, Theatre: Theatre{Map: r.Map, Sure: true}, Call: call, QNH: 1013, WindOK: true, Sees: true}
	l := []recEvent{}
	at := func(t float64) *Airfield {
		b := first
		for _, p := range r.Own {
			if p[0] <= t {
				b, _ = nearestOn(r.Map, p[1], p[2])
			}
		}
		return b
	}
	plane := func(k, id, typ string, t, lat, lon, alt float64) recEvent {
		b, d := nearestOn(r.Map, lat, lon)
		g := 0.0
		if d < 3000 && alt-b.ElevFt < 60 { // the airfield elevation is approximate
			g = 1
		}
		return recEvent{K: k, T: t, ID: id, Type: typ, P: []float64{lat, lon, alt * ft, g}}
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
	svc, name := svcGround, ""
	for i, x := range f.Lines {
		t := math.Max(sec(x.Time), 1)
		switch x.Who {
		case "atc":
			l = append(l, recEvent{K: "r", T: t + 0.2, Text: x.Text})
		case "moi":
			fd := at(t)
			for _, y := range f.Lines[i+1 : min(i+2, len(f.Lines))] {
				for s, n := range svcNames {
					if a, _, ok := strings.Cut(y.Text, " "+n+","); ok && y.Who == "atc" {
						svc, name = s, a[strings.LastIndex(a, ", ")+2:]
					}
				}
			}
			if g := fieldNamed(r.Map, name); g != nil {
				fd = g
			}
			hz := fd.Freqs(svc)
			if routeSvc(svc) {
				hz = zoneOf[fd].freqs(svc)
			}
			l = append(l, recEvent{K: "m", T: t + 0.1, Text: x.Text, F: hz, On: true})
		}
	}
	sort.SliceStable(l, func(i, j int) bool { return l[i].T < l[j].T })
	return append([]recEvent{{K: "env", Env: env}}, l...)
}

// TestRecordedFlights replays the real flights kept outside the repository: OGMA_FLIGHTS=folder.
// A flight already replayed by another version is compared with it.
func TestRecordedFlights(t *testing.T) {
	dir := os.Getenv("OGMA_FLIGHTS")
	if dir == "" {
		t.Skip("OGMA_FLIGHTS missing")
	}
	name := func(id, ext string) string { // recordings made up to 0.47.1 have their old names
		if f := filepath.Join(dir, id+oldExts[ext]); exists(f) {
			return f
		}
		return filepath.Join(dir, id+ext)
	}
	l, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	sort.Strings(l)
	for _, f := range l {
		id := strings.TrimSuffix(filepath.Base(f), ".json")
		ev, err := readRec(name(id, ".rec"))
		if err != nil {
			var fl Flight
			var tr Trail
			b, _ := os.ReadFile(f)
			c, err := os.ReadFile(name(id, ".trail"))
			if err != nil || json.Unmarshal(b, &fl) != nil || json.Unmarshal(c, &tr) != nil {
				t.Log(id, ": no track")
				continue
			}
			ev = oldRec(&fl, &tr)
		}
		res := rerun(ev)
		base := flown(ev)
		if r, ok := readRerun(name(id, ".rerun")); ok {
			base = r.Result
		}
		rep := res.against(base)
		t.Logf("%s: %d messages, %d identical, compared with %s", id, len(res.Msgs), rep.Same, base.Version)
		for i, x := range res.Auto {
			t.Logf("  unprompted at %d s: %s", res.when[i], x)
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
			b, _ := json.Marshal(recReport{Result: res})
			os.WriteFile(name(id, ".rerun"), b, 0o644)
		}
	}
}

// Three Su-25s take off one behind the other. ATC must not alert the leader about
// their own wingmen during the join-up.
func TestTrailDeparture(t *testing.T) {
	r := newRig(t, "far")
	o := r.e.Tr.Own
	r.p.Flight = 2
	o.gndAt = r.now.Add(-2 * time.Minute)
	w := &Track{ID: "w", Type: o.Type, Pos: o.Pos.Sub(dirVec(o.Trk).Mul(2.5 * nm)), AltFt: o.AltFt, GS: o.GS + 60, Trk: o.Trk, Seen: r.now, gndAt: r.now.Add(-100 * time.Second)}
	r.e.Tr.Others["w"] = w
	if !r.e.wingmen(r.p)["w"] {
		t.Error("joining wingman not recognised")
	}
	w.gndAt = r.now.Add(-20 * time.Minute)
	if r.e.wingmen(r.p)["w"] {
		t.Error("unrelated aircraft taken for a wingman")
	}
}

func TestShipsAfterCallsign(t *testing.T) {
	e := newEngine(fieldNamed("Syrie", "Ramat David"))
	p := e.Pilot("own", "Nomad 1-1")
	e.Hear(p, "Ramid David Tower on a way one one, three ships request uh line up on a way zero nine.")
	if p.Flight != 3 {
		t.Error("flight of", p.Flight)
	}
}
