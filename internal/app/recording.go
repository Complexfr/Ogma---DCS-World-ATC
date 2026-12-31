package app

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
	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/traffic"
)

// Flight recording: everything ATC knew, to be able to replay the flight with
// another version of Ogma and compare its answers. One JSON line per event,
// compressed, next to the transcript.

const (
	recNear  = 5 * geo.Nm
	recFar   = 40 * geo.Nm
	recFlush = time.Minute
	recMax   = 40 << 20 // bytes before compression
)

type recEvent struct {
	K    string    `json:"k"` // "env", "o" you, "a" aircraft, "m" message, "r" answer, "n" reported defect
	T    float64   `json:"t"` // seconds since the start
	ID   string    `json:"id,omitempty"`
	Type string    `json:"type,omitempty"`
	Side string    `json:"side,omitempty"`
	P    []float64 `json:"p,omitempty"` // latitude, longitude, metres, 1 on the ground, gear
	Text string    `json:"text,omitempty"`
	F    []float64 `json:"f,omitempty"` // transmitted frequencies
	On   bool      `json:"on,omitempty"`
	Env  *recEnv   `json:"env,omitempty"`
}

// recEnv is the general situation, written when it changes.
type recEnv struct {
	V       string        `json:"v"` // Ogma version
	T0      string        `json:"t0,omitempty"`
	Map     string        `json:"map"`
	Field   string        `json:"field"`
	Lock    bool          `json:"lock,omitempty"` // airfield chosen by hand
	Theatre geo.Theatre   `json:"theatre"`
	Plane   string        `json:"plane,omitempty"`
	Call    string        `json:"call"`
	Names   []string      `json:"names,omitempty"`
	Force   string        `json:"force,omitempty"`
	WindDir float64       `json:"windDir"`
	WindKt  float64       `json:"windKt"`
	WindOK  bool          `json:"windOK"`
	QNH     float64       `json:"qnh"`
	InHg    bool          `json:"inhg,omitempty"`
	HPa     bool          `json:"hpa,omitempty"`
	Wx      model.Weather `json:"wx"`
	French  bool          `json:"french,omitempty"`
	Range   bool          `json:"range,omitempty"`
	Moods   bool          `json:"moods,omitempty"`
	Awacs   string        `json:"awacs,omitempty"`
	Own     [][]float64   `json:"own,omitempty"` // preset channels
	OwnType string        `json:"ownType,omitempty"`
	Busy    []float64     `json:"busy,omitempty"`
	Sees    bool          `json:"sees"`
}

type recorder struct {
	t0    time.Time
	pre   []recEvent // the last seconds before the first message
	buf   bytes.Buffer
	out   []byte // compressed, not yet on the disk
	env   string
	size  int
	flush time.Time
	far   map[string]time.Time
	id    string // flight being written
}

func recPath(dir, id string) string { return store.FlightPath(dir, id, ".rec") }

func (a *App) recEnv() *recEnv {
	e := a.e
	v := &recEnv{V: online.Version, Map: e.F.Map, Field: e.F.Main().Name, Lock: a.cfg.Field != "", Theatre: e.Theatre, Plane: a.plane, Call: a.cfg.Callsign, Force: e.Force,
		WindDir: math.Round(e.WindDir), WindKt: math.Round(e.WindKt), WindOK: e.WindOK, QNH: math.Round(e.QNH*10) / 10, InHg: e.InHg, HPa: e.HPa, Wx: e.Wx, French: e.French, Range: e.Range, Moods: e.Moods, Awacs: e.Awacs, Sees: e.Tr.SeesOthers}
	if p := e.Pilots["own"]; p != nil {
		v.Names = p.Names
	}
	if b := e.Presets; b != nil {
		v.Own, v.OwnType, v.Busy = b.Own, b.Type, b.Busy
	}
	return v
}

func (r *recorder) at(now time.Time) float64 {
	return math.Round(now.Sub(r.t0).Seconds()*10) / 10
}

// recording opens the recording of the current flight, nil if there is no need
// (lock held).
func (a *App) recording() *recorder {
	r := &a.recd
	if a.cfg.Source != "dcs" || a.fl == nil || a.fl.Sim {
		return nil
	}
	if r.id != a.fl.ID {
		a.recSave()
		pre := r.pre
		*r = recorder{id: a.fl.ID, t0: a.e.Now(), flush: a.e.Now(), far: map[string]time.Time{}}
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
			r.put(x)
		}
	}
	if r.size > recMax {
		return nil
	}
	return r
}

func (r *recorder) put(x recEvent) {
	b, err := json.Marshal(x)
	if err != nil {
		return
	}
	r.size += len(b) + 1
	r.buf.Write(append(b, '\n'))
}

// recNote writes the general situation if it changed.
func (a *App) recNote(r *recorder, t float64) {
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
	r.put(recEvent{K: "env", T: t, Env: v})
}

func obsOf(k string, t *traffic.Track, at float64) recEvent {
	g := 0.0
	if t.Ground {
		g = 1
	}
	r6 := func(v float64) float64 { return math.Round(v*1e6) / 1e6 }
	return recEvent{K: k, T: at, ID: t.ID, Type: t.Type, Side: t.Side, P: []float64{r6(t.Raw[0]), r6(t.Raw[1]), math.Round(t.Raw[2]*10) / 10, g}}
}

// recTick stores everyone's position, every second (lock held).
func (a *App) recTick(now time.Time) {
	o := a.e.Tr.Own
	if a.recd.id != "" && (a.fl == nil || a.fl.ID != a.recd.id) { // flight over
		a.recSave()
		a.recd = recorder{}
	}
	if a.cfg.Source != "dcs" || o == nil || a.paused || now.Sub(o.Seen) > 3*time.Second {
		return
	}
	r := a.recording()
	frame := func(at float64, far bool) []recEvent {
		me := obsOf("o", o, at)
		if a.e.GearSeen {
			me.P = append(me.P, a.e.Gear)
		}
		l := []recEvent{me}
		for _, t := range a.e.Tr.List() {
			d := t.Pos.Sub(o.Pos).Len()
			if d > recFar || d > recNear && !far {
				continue
			}
			l = append(l, obsOf("a", t, at))
		}
		return l
	}
	if r == nil {
		if a.fl == nil {
			p := &a.recd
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
		r.put(x)
	}
	if now.Sub(r.flush) > recFlush {
		a.recSave()
	}
}

// recSave appends to the file what is waiting in memory (lock held). What could not be
// written, for example because the disk is full, waits for the next time.
func (a *App) recSave() {
	r := &a.recd
	r.flush = a.e.Now()
	if r.id == "" || r.buf.Len() == 0 && len(r.out) == 0 {
		return
	}
	if r.buf.Len() > 0 {
		var z bytes.Buffer
		w, _ := gzip.NewWriterLevel(&z, gzip.BestCompression)
		w.Write(r.buf.Bytes())
		w.Close()
		r.out = append(r.out, z.Bytes()...)
		r.buf.Reset()
	}
	if os.MkdirAll(store.FlightDir(a.dir), 0o755) != nil {
		return
	}
	f, err := os.OpenFile(recPath(a.dir, r.id), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	r.send(f)
}

// send writes the compressed blocks. If only a part could be written, the next call
// continues from there: an interruption only loses the last block.
func (r *recorder) send(w io.Writer) {
	n, _ := w.Write(r.out)
	r.out = r.out[n:]
}

// lastSave writes what is still in memory before Ogma closes. It gives up after a while,
// so that a stuck Ogma can always be closed.
func (a *App) lastSave(wait time.Duration) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		a.under(func() { a.saveFlight(); a.recSave() })
	}()
	select {
	case <-done:
	case <-time.After(wait):
	}
}

func (a *App) recSaid(text string, tuned []float64, on bool) {
	if r := a.recording(); r != nil {
		t := r.at(a.e.Now())
		a.recNote(r, t)
		r.put(recEvent{K: "m", T: t, Text: text, F: tuned, On: on})
	}
}

func (a *App) recReply(text string) {
	if a.fl == nil {
		return
	}
	if r := a.recording(); r != nil {
		r.put(recEvent{K: "r", T: r.at(a.e.Now()), Text: text})
	}
}

// readRec reads a recording, even a truncated one.
func readRec(f string) ([]recEvent, error) {
	b, err := os.ReadFile(f)
	if err != nil {
		return nil, err
	}
	z, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	b, _ = io.ReadAll(io.LimitReader(z, 4*recMax))
	var l []recEvent
	for _, x := range bytes.Split(b, []byte("\n")) {
		var v recEvent
		if len(x) > 0 && json.Unmarshal(x, &v) == nil {
			l = append(l, v)
		}
	}
	return l, nil
}

// ---- Replay with this version ----------------------------------------------------

const (
	gotOK   = "compris"
	gotLost = "incompris" // "say again"
	gotNone = "muet"
)

type recMsg struct {
	T    float64  `json:"t"`
	Said string   `json:"said"`
	Got  []string `json:"got"`
	Kind string   `json:"kind"`
}

type recResult struct {
	Version string   `json:"version"`
	Msgs    []recMsg `json:"msgs"`
	Auto    []string `json:"auto"` // unprompted messages from ATC
	when    []int    // their time, in seconds
}

type recDiff struct {
	T        float64 `json:"t"`
	Said     string  `json:"said"`
	Old      string  `json:"old"`
	New      string  `json:"new"`
	Verdict  string  `json:"verdict"` // "mieux", "moins bien" or "autre"
	WhenText string  `json:"time,omitempty"`
}

type recReport struct {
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
		return gotLost
	}
	return gotOK
}

// rerun replays a flight: same positions, same weather, same phrases.
func rerun(l []recEvent) recResult {
	res := recResult{Version: online.Version, Msgs: []recMsg{}, Auto: []string{}}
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
	env := func(v *recEnv) {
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
					res.Auto, res.when = append(res.Auto, s), append(res.when, int(now.Sub(t0).Seconds()))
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
			res.Msgs = append(res.Msgs, recMsg{T: x.T, Said: x.Text})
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

// flown returns the answers received in flight, in the same form.
func flown(l []recEvent) recResult {
	res := recResult{}
	for _, x := range l {
		switch x.K {
		case "env":
			if x.Env != nil && res.Version == "" {
				res.Version = x.Env.V
			}
		case "m":
			res.Msgs = append(res.Msgs, recMsg{T: x.T, Said: x.Text})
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

// against compares two replays of the same flight.
func (n recResult) against(o recResult) recReport {
	r := recReport{Result: n, Before: o.Version}
	for i, m := range n.Msgs {
		if i >= len(o.Msgs) || o.Msgs[i].Said != m.Said {
			break
		}
		a, b := strings.Join(o.Msgs[i].Got, " / "), strings.Join(m.Got, " / ")
		if sameSay(a) == sameSay(b) {
			r.Same++
			continue
		}
		v, w := "autre", o.Msgs[i].Kind
		if m.Kind == gotOK && w == gotLost {
			v = "mieux"
		} else if m.Kind == gotLost && w != gotLost || m.Kind == gotNone && w == gotOK {
			v = "moins bien"
		}
		r.Diffs = append(r.Diffs, recDiff{T: m.T, Said: m.Said, Old: a, New: b, Verdict: v})
	}
	left := map[string]int{}
	for _, x := range o.Auto {
		left[sameSay(x)]++
	}
	for _, x := range n.Auto {
		if k := sameSay(x); left[k] > 0 {
			left[k]--
		} else {
			r.Diffs = append(r.Diffs, recDiff{New: x, Verdict: "autre"})
		}
	}
	for _, x := range o.Auto {
		if k := sameSay(x); left[k] > 0 {
			left[k]--
			r.Diffs = append(r.Diffs, recDiff{Old: x, Verdict: "autre"})
		}
	}
	return r
}

func rerunPath(dir, id string) string { return store.FlightPath(dir, id, ".rerun") }

func readRerun(f string) (r recReport, ok bool) {
	b, err := os.ReadFile(f)
	return r, err == nil && json.Unmarshal(b, &r) == nil
}

// rerunAll replays the flights this version has not seen yet. Run in a separate
// program, so as never to disturb a flight. skip is the current flight.
func rerunAll(dir, skip string) {
	for _, id := range store.FlightIDs(dir, ".rec") {
		if id == skip {
			continue
		}
		old, had := readRerun(rerunPath(dir, id))
		if had && old.Result.Version == online.Version {
			continue
		}
		ev, err := readRec(recPath(dir, id))
		if err != nil || len(ev) == 0 {
			continue
		}
		ev = slices.DeleteFunc(ev, func(x recEvent) bool { return x.T < 0 })
		res := rerun(ev)
		rep := recReport{Result: res}
		if had {
			rep = res.against(old.Result)
		} else if fl := flown(ev); fl.Version != online.Version {
			rep = res.against(fl)
		}
		saveRerun(dir, id, rep)
	}
}

// saveRerun keeps a comparison, unless the flight was deleted meanwhile: the window runs
// in another program.
func saveRerun(dir, id string, rep recReport) {
	b, err := json.Marshal(rep)
	if err != nil || !store.Exists(recPath(dir, id)) {
		return
	}
	f := rerunPath(dir, id)
	store.ReplaceFile(f, b)
	if !store.Exists(recPath(dir, id)) {
		os.Remove(f)
	}
}

// rerunNeeded tells whether a flight is waiting to be replayed by this version.
func rerunNeeded(dir, skip string) bool {
	for _, id := range store.FlightIDs(dir, ".rec") {
		if r, ok := readRerun(rerunPath(dir, id)); id != skip && (!ok || r.Result.Version != online.Version) {
			return true
		}
	}
	return false
}

// watchReruns replays the flights when DCS is closed, then says what changed.
func (a *App) watchReruns() {
	for time.Sleep(15 * time.Second); ; time.Sleep(2 * time.Minute) {
		a.mu.Lock()
		busy, cur := a.dcsRunning || a.dcsLive || a.talking, a.recd.id
		if !busy && cur != "" { // DCS closed: this flight is over
			if a.saveFlight(); a.fl != nil && a.fl.ID == cur {
				a.fl, a.wait = nil, nil
			}
			a.recSave()
			a.recd, cur = recorder{}, ""
		}
		a.mu.Unlock()
		if busy || !rerunNeeded(a.dir, cur) {
			continue
		}
		before := a.rerunSum()
		if err := desktop.RunSelf("-rejouer", "-donnees", a.dir); err != nil {
			log.Print("flight replay: ", err)
			return
		}
		if s := a.rerunSum(); s != before && s != "" {
			a.mu.Lock()
			a.logLine("info", s, "")
			a.mu.Unlock()
		}
	}
}

// rerunSum summarises this version's comparisons.
func (a *App) rerunSum() string {
	n, msgs, bad, good := 0, 0, 0, 0
	for _, id := range store.FlightIDs(a.dir, ".rerun") {
		r, ok := readRerun(rerunPath(a.dir, id))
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

// rerunView returns a flight's comparison, nil if there is none.
func (a *App) rerunView(id string) any {
	if id == "" || id != filepath.Base(id) {
		return nil
	}
	r, ok := readRerun(rerunPath(a.dir, id))
	if !ok || r.Before == "" {
		return nil
	}
	return map[string]any{"version": r.Result.Version, "before": r.Before, "same": r.Same, "msgs": len(r.Result.Msgs), "diffs": r.Diffs}
}
