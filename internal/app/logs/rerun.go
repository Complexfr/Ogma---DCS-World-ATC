package logs

import (
	"math"
	"time"

	"ogma/internal/adapter/online"
	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/traffic"
)

// rerun is the replay of a recorded flight by this version.
type rerun struct {
	res        recResult
	e          *atc.Engine // nil before the first situation
	t0, now    time.Time
	sec        int     // seconds already played
	last       float64 // last message from the pilot, or what was proposed for it
	aided      bool    // something was proposed in flight for this message
	n          int     // number of this message, 0 in older recordings
	doubt      *desk.Doubt
	call       string
	lock, sees bool
}

// Rerun replays a flight: same positions, same weather, same phrases.
func Rerun(l []RecEvent) recResult {
	t0 := time.Date(2001, 1, 1, 12, 0, 0, 0, time.UTC)
	r := &rerun{res: recResult{Version: online.Version, Msgs: []RecMsg{}, Auto: []string{}}, t0: t0, now: t0, last: math.Inf(-1)}
	for i, x := range l {
		if x.K == "m" {
			r.aided, r.n, r.doubt = aidedAfter(l[i+1:], x.N), x.N, nil
		}
		r.play(x)
	}
	for i := range r.res.Msgs {
		r.res.Msgs[i].Kind = kindOf(r.res.Msgs[i].Got)
	}
	return r.res
}

// aidedAfter tells whether a model was asked about message n: its answer is in l, the events that follow, even
// after another message. In an older recording, without numbers, it is the one that comes before the next message.
func aidedAfter(l []RecEvent, n int) bool {
	for _, x := range l {
		if x.K == "ai" && x.N == n {
			return true
		}
		if n == 0 && x.K == "m" {
			return false
		}
	}
	return false
}

func (r *rerun) at(t float64) time.Time { return r.t0.Add(time.Duration(t * float64(time.Second))) }

func (r *rerun) own() *model.Pilot {
	if p := r.e.Pilots["own"]; p != nil {
		return p
	}
	return r.e.Pilot("own", r.call)
}

// play replays one event, after the seconds that come before it.
func (r *rerun) play(x RecEvent) {
	if x.K == "env" && x.Env != nil {
		r.now = r.at(x.T)
		r.situation(x.Env)
		return
	}
	if r.e == nil {
		return
	}
	for ; float64(r.sec+1) <= x.T; r.sec++ {
		r.now = r.t0.Add(time.Duration(r.sec+1) * time.Second)
		r.e.Tr.SeesOthers = r.sees
		r.e.Tick()
		if !r.lock {
			r.e.Vectors.Follow()
		}
	}
	r.now = r.at(x.T)
	switch x.K {
	case "o", "a":
		r.move(x)
	case "m":
		r.say(x)
	case "ai":
		r.settle(x)
	}
}

// doubtful waits for what was proposed in flight, if this version does not understand the message either.
// The replay never asks a language model.
func (r *rerun) doubtful(d desk.Doubt) bool {
	if r.aided {
		r.doubt = &d
	}
	return r.aided
}

// settle gives the engine what was proposed in flight.
func (r *rerun) settle(x RecEvent) {
	if r.doubt == nil || !x.On || x.N != r.n {
		return
	}
	r.last = x.T
	r.e.Settle(*r.doubt, x.Text)
	r.doubt = nil
}

// answer keeps what ATC says: with the pilot's message if it comes right after it. The pilot hears it at once, and
// what they say afterwards may answer it.
func (r *rerun) answer(p *model.Pilot, s string) {
	p.Airing(p.Msgs, r.now)
	p.Aired(p.Msgs, r.now)
	if n := len(r.res.Msgs); n > 0 && r.now.Sub(r.t0).Seconds()-r.last < 1.5 {
		r.res.Msgs[n-1].Got = append(r.res.Msgs[n-1].Got, s)
	} else {
		r.res.Auto, r.res.When = append(r.res.Auto, s), append(r.res.When, int(r.now.Sub(r.t0).Seconds()))
	}
}

// situation sets the airfield, the weather and the settings; the first one creates the engine.
func (r *rerun) situation(v *RecEnv) {
	f := geo.FieldNamed(v.Map, v.Field)
	if f == nil {
		return
	}
	if r.e == nil {
		r.e = atc.New(f)
		r.e.Now = func() time.Time { return r.now }
		r.e.Out, r.e.Doubt = r.answer, r.doubtful
	} else if v.Lock && f != r.e.F.Main() {
		r.e.SetField(f)
	}
	r.lock, r.sees = v.Lock, v.Sees
	e := r.e
	e.Theatre, e.Force, e.Awacs = v.Theatre, v.Force, v.Awacs
	e.WindDir, e.WindKt, e.WindOK, e.QNH, e.InHg, e.HPa = v.WindDir, v.WindKt, v.WindOK, v.QNH, v.InHg, v.HPa
	if e.Wx = v.Wx; !e.Wx.At.IsZero() {
		e.Wx.At = r.now
	}
	e.French, e.Range, e.Moods = v.French, v.Range, v.Moods
	if v.Own != nil && e.Presets == nil {
		e.Presets = &desk.PresetBook{Own: v.Own, Type: v.OwnType, Busy: v.Busy}
	}
	if e.Presets != nil {
		e.Presets.At = r.now
	}
	r.call = v.Call
	r.own().Names = append([]string{v.Call}, v.Names...)
}

// move puts an aircraft where it was.
func (r *rerun) move(x RecEvent) {
	if len(x.P) < 4 {
		return
	}
	o := traffic.Obs{ID: x.ID, Type: x.Type, Side: x.Side, Heli: x.Heli, Lat: x.P[0], Lon: x.P[1], AltM: x.P[2], AGLm: 1000 * (1 - x.P[3])}
	if x.K == "a" {
		r.e.Tr.Put(o, r.now)
		return
	}
	r.e.Tr.SetOwn(o, r.now)
	if len(x.P) > 4 {
		r.e.SetGear(x.P[4])
	}
}

// say transmits a message of the pilot again.
func (r *rerun) say(x RecEvent) {
	r.last = x.T
	r.res.Msgs = append(r.res.Msgs, RecMsg{T: x.T, Said: x.Text})
	e := r.e
	p, text := r.own(), e.English(x.Text)
	if x.Ago > 0 {
		e.Began = r.at(x.T - x.Ago)
	}
	if x.Read != nil {
		e.Read = &desk.Reading{Act: x.Read.Act, Intent: x.Read.Intent, Sure: x.Read.Sure}
	}
	defer func() { e.Began, e.Read = time.Time{}, nil }()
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
		if !r.lock {
			e.Remap(x.F)
		}
		e.Receive(r.own(), text, x.F)
	}
}
