package logs

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"log"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"ogma/internal/adapter/desktop"
	"ogma/internal/adapter/online"
	"ogma/internal/adapter/store"
	"ogma/internal/app/core"
	"ogma/internal/domain/analysis"
	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/traffic"
)

// Recorder records the flights to replay them with a newer version.
type Recorder struct {
	*core.Base
	Session *Session
}

// Replay prepares the replay: everything in miles around the first point.
func (a *Recorder) Replay(id string) map[string]any {
	a.Mu.Lock()
	a.Session.SaveFlight()
	a.Mu.Unlock()
	none := map[string]any{"error": "Aucune trajectoire gardée pour ce vol."}
	if id != filepath.Base(id) || strings.ContainsAny(id, `/\`) {
		return none
	}
	var r analysis.Trail
	b, err := os.ReadFile(TrailPath(a.Dir, id))
	if err != nil || json.Unmarshal(b, &r) != nil || len(r.Own) == 0 {
		return none
	}
	f, _ := NearestOn(r.Map, r.Own[0][1], r.Own[0][2])
	if f == nil {
		return none
	}
	xy := func(lat, lon float64) (float64, float64) {
		v := f.Local(lat, lon)
		return math.Round(v.X/geo.Nm*1000) / 1000, math.Round(v.Y/geo.Nm*1000) / 1000
	}
	own := make([][6]float64, len(r.Own))
	for i, p := range r.Own {
		x, y := xy(p[1], p[2])
		own[i] = [6]float64{p[0], x, y, p[3], p[4], p[5]}
	}
	oth := []map[string]any{}
	for _, m := range r.Oth {
		if m == nil || len(m.P) < 2 {
			continue
		}
		l := make([][4]float64, len(m.P))
		for i, p := range m.P {
			x, y := xy(p[1], p[2])
			l[i] = [4]float64{p[0], x, y, p[3]}
		}
		oth = append(oth, map[string]any{"type": m.Type, "p": l})
	}
	fl := []map[string]any{}
	for _, x := range geo.Fields {
		if x.Map != r.Map {
			continue
		}
		for _, s := range x.Strips {
			d := geo.DirVec(s.Course).Mul(s.Length)
			ax, ay := xy(s.Lat, s.Lon)
			bx, by := xy(s.Geo(d))
			if math.Hypot(ax, ay) < 400 {
				fl = append(fl, map[string]any{"name": x.Name, "a": [2]float64{ax, ay}, "b": [2]float64{bx, by}})
			}
		}
	}
	return map[string]any{"t0": r.T0, "own": own, "oth": oth, "fields": fl}
}

// Flight recording: everything ATC knew, to be able to replay the flight with
// another version of Ogma and compare its answers. One JSON line per event,
// compressed, next to the transcript.

const (
	recNear = 5 * geo.Nm
	recFar  = 40 * geo.Nm
	recMax  = 40 << 20 // bytes before compression
)

func (a *Recorder) recEnv() *RecEnv {
	e := a.E
	v := &RecEnv{V: online.Version, Map: e.F.Map, Field: e.F.Main().Name, Lock: a.Cfg.Field != "", Theatre: e.Theatre, Plane: a.Plane, Call: a.Cfg.Callsign, Force: e.Force,
		WindDir: math.Round(e.WindDir), WindKt: math.Round(e.WindKt), WindOK: e.WindOK, QNH: math.Round(e.QNH*10) / 10, InHg: e.InHg, HPa: e.HPa, Wx: e.Wx, French: e.French, Range: e.Range, Moods: e.Moods, Awacs: e.Awacs, Sees: e.Tr.SeesOthers}
	if p := e.Pilots["own"]; p != nil {
		v.Names = p.Names
	}
	if b := e.Presets; b != nil {
		v.Own, v.OwnType, v.Busy = b.Own, b.Type, b.Busy
	}
	return v
}

// recording opens the recording of the current flight, nil if there is no need
// (lock held).
func (a *Recorder) recording() *recorder {
	r := &a.Session.Recd
	if a.Cfg.Source != "dcs" || a.Session.Fl == nil || a.Session.Fl.Sim {
		return nil
	}
	if r.Id != a.Session.Fl.ID {
		a.Session.RecSave()
		pre := r.pre
		*r = recorder{Id: a.Session.Fl.ID, t0: a.E.Now(), flush: a.E.Now(), far: map[string]time.Time{}}
		if len(pre) > 0 {
			r.t0 = r.t0.Add(-time.Duration(len(pre)) * time.Second)
		}
		a.recNote(r, 0)
		n := map[float64]int{}
		for _, x := range pre { // each past second keeps its index
			if _, ok := n[x.T]; !ok {
				n[x.T] = len(n)
			}
			x.T = float64(n[x.T])
			r.Put(x)
		}
	}
	if r.size > recMax {
		return nil
	}
	return r
}

// recNote writes the general situation if it changed.
func (a *Recorder) recNote(r *recorder, t float64) {
	v := a.recEnv()
	b, _ := json.Marshal(v)
	if string(b) == r.env {
		return
	}
	first := r.env == ""
	r.env = string(b)
	if first {
		v.T0 = r.t0.Format("15:04:05")
	}
	r.Put(RecEvent{K: "env", T: t, Env: v})
}

func obsOf(k string, t *traffic.Track, at float64) RecEvent {
	g := 0.0
	if t.Ground {
		g = 1
	}
	r6 := func(v float64) float64 { return math.Round(v*1e6) / 1e6 }
	return RecEvent{K: k, T: at, ID: t.ID, Type: t.Type, Side: t.Side, P: []float64{r6(t.Raw[0]), r6(t.Raw[1]), math.Round(t.Raw[2]*10) / 10, g}}
}

// RecTick stores everyone's position, every second (lock held).
func (a *Recorder) RecTick(now time.Time) {
	o := a.E.Tr.Own
	if a.Session.Recd.Id != "" && (a.Session.Fl == nil || a.Session.Fl.ID != a.Session.Recd.Id) { // flight over
		a.Session.RecSave()
		a.Session.Recd = recorder{}
	}
	if a.Cfg.Source != "dcs" || o == nil || a.Paused || now.Sub(o.Seen) > 3*time.Second {
		return
	}
	r := a.recording()
	frame := func(at float64, far bool) []RecEvent {
		me := obsOf("o", o, at)
		if a.E.GearSeen {
			me.P = append(me.P, a.E.Gear)
		}
		l := []RecEvent{me}
		for _, t := range a.E.Tr.List() {
			d := t.Pos.Sub(o.Pos).Len()
			if d > recFar || d > recNear && !far {
				continue
			}
			l = append(l, obsOf("a", t, at))
		}
		return l
	}
	if r == nil {
		if a.Session.Fl == nil {
			p := &a.Session.Recd
			at := float64(now.Unix())
			for len(p.pre) > 0 && at-p.pre[0].T > 3 {
				p.pre = p.pre[1:]
			}
			p.pre = append(p.pre, frame(at, true)...)
		}
		return
	}
	a.recNote(r, r.at(now))
	for _, x := range frame(r.at(now), now.Unix()%5 == 0) {
		r.Put(x)
	}
	if now.Sub(r.flush) > recFlush {
		a.Session.RecSave()
	}
}

// LastSave writes what is still in memory before Ogma closes. It gives up after a while,
// so that a stuck Ogma can always be closed.
func (a *Recorder) LastSave(wait time.Duration) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		a.Under(func() { a.Session.SaveFlight(); a.Session.RecSave() })
	}()
	select {
	case <-done:
	case <-time.After(wait):
	}
}

func (a *Recorder) RecSaid(text string, tuned []float64, on bool) {
	if r := a.recording(); r != nil {
		t := r.at(a.E.Now())
		a.recNote(r, t)
		r.Put(RecEvent{K: "m", T: t, Text: text, F: tuned, On: on})
	}
}

func (a *Recorder) RecReply(text string) {
	if a.Session.Fl == nil {
		return
	}
	if r := a.recording(); r != nil {
		r.Put(RecEvent{K: "r", T: r.at(a.E.Now()), Text: text})
	}
}

// ReadRec reads a recording, even a truncated one.
func ReadRec(f string) ([]RecEvent, error) {
	b, err := os.ReadFile(f)
	if err != nil {
		return nil, err
	}
	z, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	b, _ = io.ReadAll(io.LimitReader(z, 4*recMax))
	var l []RecEvent
	for _, x := range bytes.Split(b, []byte("\n")) {
		var v RecEvent
		if len(x) > 0 && json.Unmarshal(x, &v) == nil {
			l = append(l, v)
		}
	}
	return l, nil
}

// ---- Replay with this version ----------------------------------------------------

const (
	GotOK   = "compris"
	GotLost = "incompris" // "say again"
	gotNone = "muet"
)

type RecMsg struct {
	T    float64  `json:"t"`
	Said string   `json:"said"`
	Got  []string `json:"got"`
	Kind string   `json:"kind"`
}

type recDiff struct {
	T        float64 `json:"t"`
	Said     string  `json:"said"`
	Old      string  `json:"old"`
	New      string  `json:"new"`
	Verdict  string  `json:"verdict"` // "mieux", "moins bien" or "autre"
	WhenText string  `json:"time,omitempty"`
}

type RecReport struct {
	Result recResult `json:"result"`
	Before string    `json:"before,omitempty"` // compared version
	Same   int       `json:"same"`
	Diffs  []recDiff `json:"diffs,omitempty"`
}

var reAskAgain = regexp.MustCompile(`(?i)\bsay again\b|did not understand|répétez|repetez|pas compris|say your position and intentions`)

func kindOf(got []string) string {
	switch {
	case len(got) == 0:
		return gotNone
	case reAskAgain.MatchString(strings.Join(got, " ")):
		return GotLost
	}
	return GotOK
}

// Rerun replays a flight: same positions, same weather, same phrases.
func Rerun(l []RecEvent) recResult {
	res := recResult{Version: online.Version, Msgs: []RecMsg{}, Auto: []string{}}
	var e *atc.Engine
	t0 := time.Date(2001, 1, 1, 12, 0, 0, 0, time.UTC)
	now := t0
	var lock, sees bool
	call := ""
	own := func() *model.Pilot {
		if p := e.Pilots["own"]; p != nil {
			return p
		}
		return e.Pilot("own", call)
	}
	last := math.Inf(-1) // last message from the pilot
	env := func(v *RecEnv) {
		f := geo.FieldNamed(v.Map, v.Field)
		if f == nil {
			return
		}
		if e == nil {
			e = atc.New(f)
			e.Now = func() time.Time { return now }
			e.Out = func(p *model.Pilot, s string) {
				if n := len(res.Msgs); n > 0 && now.Sub(t0).Seconds()-last < 1.5 {
					res.Msgs[n-1].Got = append(res.Msgs[n-1].Got, s)
				} else {
					res.Auto, res.When = append(res.Auto, s), append(res.When, int(now.Sub(t0).Seconds()))
				}
			}
		} else if v.Lock && f != e.F.Main() {
			e.SetField(f)
		}
		lock, sees = v.Lock, v.Sees
		e.Theatre, e.Force, e.Awacs = v.Theatre, v.Force, v.Awacs
		e.WindDir, e.WindKt, e.WindOK, e.QNH, e.InHg, e.HPa = v.WindDir, v.WindKt, v.WindOK, v.QNH, v.InHg, v.HPa
		if e.Wx = v.Wx; !e.Wx.At.IsZero() {
			e.Wx.At = now
		}
		e.French, e.Range, e.Moods = v.French, v.Range, v.Moods
		if v.Own != nil && e.Presets == nil {
			e.Presets = &desk.PresetBook{Own: v.Own, Type: v.OwnType, Busy: v.Busy}
		}
		if e.Presets != nil {
			e.Presets.At = now
		}
		call = v.Call
		own().Names = append([]string{v.Call}, v.Names...)
	}
	sec := 0
	for _, x := range l {
		if x.K == "env" && x.Env != nil {
			now = t0.Add(time.Duration(x.T * float64(time.Second)))
			env(x.Env)
			continue
		}
		if e == nil {
			continue
		}
		for ; float64(sec+1) <= x.T; sec++ {
			now = t0.Add(time.Duration(sec+1) * time.Second)
			e.Tr.SeesOthers = sees
			e.Tick()
			if !lock {
				e.Vectors.Follow()
			}
		}
		now = t0.Add(time.Duration(x.T * float64(time.Second)))
		switch x.K {
		case "o", "a":
			if len(x.P) < 4 {
				continue
			}
			o := traffic.Obs{ID: x.ID, Type: x.Type, Side: x.Side, Lat: x.P[0], Lon: x.P[1], AltM: x.P[2], AGLm: 1000 * (1 - x.P[3])}
			if x.K == "a" {
				e.Tr.Put(o, now)
				continue
			}
			e.Tr.SetOwn(o, now)
			if len(x.P) > 4 {
				e.SetGear(x.P[4])
			}
		case "m":
			last = x.T
			res.Msgs = append(res.Msgs, RecMsg{T: x.T, Said: x.Text})
			p, text := own(), e.English(x.Text)
			switch {
			case !x.On:
				e.OnAir = false
				if svc := e.Addressed(text); svc != "" {
					e.HearSide(svc, text)
				} else {
					p.Svc = ""
					e.Hear(p, text)
				}
			case len(x.F) > 0:
				if !lock {
					e.Remap(x.F)
				}
				e.Receive(own(), text, x.F)
			}
		}
	}
	for i := range res.Msgs {
		res.Msgs[i].Kind = kindOf(res.Msgs[i].Got)
	}
	return res
}

// Flown returns the answers received in flight, in the same form.
func Flown(l []RecEvent) recResult {
	res := recResult{}
	for _, x := range l {
		switch x.K {
		case "env":
			if x.Env != nil && res.Version == "" {
				res.Version = x.Env.V
			}
		case "m":
			res.Msgs = append(res.Msgs, RecMsg{T: x.T, Said: x.Text})
		case "r":
			if n := len(res.Msgs); n > 0 && x.T-res.Msgs[n-1].T < 1.5 {
				res.Msgs[n-1].Got = append(res.Msgs[n-1].Got, x.Text)
			} else {
				res.Auto = append(res.Auto, x.Text)
			}
		}
	}
	for i := range res.Msgs {
		res.Msgs[i].Kind = kindOf(res.Msgs[i].Got)
	}
	return res
}

var (
	reDrawn  = regexp.MustCompile(`(squawk|transpondeur|mode 1 code|mode 1) \d+`) // drawn at random
	reSpaces = regexp.MustCompile(`\s+`)
)

func sameSay(s string) string {
	s = strings.NewReplacer("good day, ", "", "welcome, ", "", "bonjour, ", "").Replace(s) // depends on the controller
	s = reDrawn.ReplaceAllString(strings.ToLower(s), "$1 #")
	return reSpaces.ReplaceAllString(s, " ")
}

func RerunPath(dir, id string) string { return store.FlightPath(dir, id, ".rerun") }

func ReadRerun(f string) (r RecReport, ok bool) {
	b, err := os.ReadFile(f)
	return r, err == nil && json.Unmarshal(b, &r) == nil
}

// RerunAll replays the flights this version has not seen yet. Run in a separate
// program, so as never to disturb a flight. skip is the current flight.
func RerunAll(dir, skip string) {
	for _, id := range store.FlightIDs(dir, ".rec") {
		if id == skip {
			continue
		}
		old, had := ReadRerun(RerunPath(dir, id))
		if had && old.Result.Version == online.Version {
			continue
		}
		ev, err := ReadRec(RecPath(dir, id))
		if err != nil || len(ev) == 0 {
			continue
		}
		ev = slices.DeleteFunc(ev, func(x RecEvent) bool { return x.T < 0 })
		res := Rerun(ev)
		rep := RecReport{Result: res}
		if had {
			rep = res.Against(old.Result)
		} else if fl := Flown(ev); fl.Version != online.Version {
			rep = res.Against(fl)
		}
		SaveRerun(dir, id, rep)
	}
}

// SaveRerun keeps a comparison, unless the flight was deleted meanwhile: the window runs
// in another program.
func SaveRerun(dir, id string, rep RecReport) {
	b, err := json.Marshal(rep)
	if err != nil || !store.Exists(RecPath(dir, id)) {
		return
	}
	f := RerunPath(dir, id)
	store.ReplaceFile(f, b)
	if !store.Exists(RecPath(dir, id)) {
		os.Remove(f)
	}
}

// RerunNeeded tells whether a flight is waiting to be replayed by this version.
func RerunNeeded(dir, skip string) bool {
	for _, id := range store.FlightIDs(dir, ".rec") {
		if r, ok := ReadRerun(RerunPath(dir, id)); id != skip && (!ok || r.Result.Version != online.Version) {
			return true
		}
	}
	return false
}

// WatchReruns replays the flights when DCS is closed, then says what changed.
func (a *Recorder) WatchReruns() {
	for ok := a.Life.Pause(15 * time.Second); ok; ok = a.Life.Pause(2 * time.Minute) {
		a.Mu.Lock()
		busy, cur := a.DcsRunning || a.DcsLive || a.Talking, a.Session.Recd.Id
		if !busy && cur != "" { // DCS closed: this flight is over
			if a.Session.SaveFlight(); a.Session.Fl != nil && a.Session.Fl.ID == cur {
				a.Session.Fl, a.Session.Wait = nil, nil
			}
			a.Session.RecSave()
			a.Session.Recd, cur = recorder{}, ""
		}
		a.Mu.Unlock()
		if busy || !RerunNeeded(a.Dir, cur) {
			continue
		}
		before := a.RerunSum()
		if err := desktop.RunSelf("-rejouer", "-donnees", a.Dir); err != nil {
			log.Print("flight replay: ", err)
			return
		}
		if s := a.RerunSum(); s != before && s != "" {
			a.Mu.Lock()
			a.LogLine("info", s, "")
			a.Mu.Unlock()
		}
	}
}

// RerunSum summarises this version's comparisons.
func (a *Recorder) RerunSum() string {
	n, msgs, bad, good := 0, 0, 0, 0
	for _, id := range store.FlightIDs(a.Dir, ".rerun") {
		r, ok := ReadRerun(RerunPath(a.Dir, id))
		if !ok || r.Before == "" || r.Before == online.Version || r.Result.Version != online.Version {
			continue
		}
		n++
		msgs += len(r.Result.Msgs)
		for _, d := range r.Diffs {
			switch d.Verdict {
			case "mieux":
				good++
			case "moins bien":
				bad++
			}
		}
	}
	if n == 0 {
		return ""
	}
	return rerunText(n, msgs, good, bad)
}

func rerunText(n, msgs, good, bad int) string {
	return "Vols rejoués avec la version " + online.Version + " : " + strconv.Itoa(n) + ". Messages : " + strconv.Itoa(msgs) + ". Mieux compris : " + strconv.Itoa(good) + ". Moins bien compris : " + strconv.Itoa(bad) + "."
}

// RerunView returns a flight's comparison, nil if there is none.
func (a *Recorder) RerunView(id string) any {
	if id == "" || id != filepath.Base(id) {
		return nil
	}
	r, ok := ReadRerun(RerunPath(a.Dir, id))
	if !ok || r.Before == "" {
		return nil
	}
	return map[string]any{"version": r.Result.Version, "before": r.Before, "same": r.Same, "msgs": len(r.Result.Msgs), "diffs": r.Diffs}
}
