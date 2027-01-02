package logs

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"log"
	"math"
	"os"
	"time"

	"ogma/internal/adapter/store"
	"ogma/internal/app/core"
	"ogma/internal/config"
	"ogma/internal/domain/aircraft"
	"ogma/internal/domain/analysis"
	"ogma/internal/domain/atc/carrier"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// Session records the current flight.
type Session struct {
	*core.Base

	Fl   *analysis.Flight  // current session, for the debrief
	Wait *analysis.Waiting // instruction to repeat
	Recd tape
}

// Flight returns the current session, or starts one.
func (a *Session) Flight() *analysis.Flight {
	now := time.Now()
	if a.Fl == nil || now.Sub(a.Fl.Last) > config.Review.FlightGap {
		a.SaveFlight()
		a.Fl = &analysis.Flight{ID: now.Format(store.FlightID), Faults: map[string]int{}, Lands: []string{}, Sim: a.Cfg.Source == "sim"}
	}
	f := a.Fl
	f.Last = now
	if f.Field = a.E.F.Name; !f.Sim && a.Plane != "" {
		f.Plane = aircraft.Of(a.Plane).Name
	}
	return f
}

func (a *Session) Note(who, text string, g *model.Grade) {
	f := a.Flight()
	if len(f.Lines) < 2000 {
		f.Lines = append(f.Lines, analysis.FlightLine{Time: time.Now().Format("15:04:05"), Who: who, Text: text, Grade: g, Ph: a.LegNow()})
	}
	if who == "moi" {
		a.Wait = nil
	}
	f.Dirty = true
}

func (a *Session) SaveFlight() {
	f := a.Fl
	if f != nil && a.Recd.Id == f.ID && a.E.Now().Sub(a.Recd.flush) > config.Review.FlushEvery {
		a.RecSave()
	}
	if f == nil || f.Said == 0 {
		return
	}
	a.saveTrail(f)
	if !f.Dirty {
		return
	}
	if os.MkdirAll(store.FlightDir(a.Dir), 0o755) != nil {
		return
	}
	b, _ := json.Marshal(f)
	f.Dirty = store.ReplaceFile(store.FlightPath(a.Dir, f.ID, ".json"), b) != nil // tried again later
	l := store.FlightIDs(a.Dir, ".json")
	if n := len(l) - config.Review.Flights; n > 0 {
		for _, id := range store.FlightIDs(a.Dir, "") { // also those with only a recording
			if id < l[n] && id != f.ID {
				store.DeleteFlight(a.Dir, id)
			}
		}
	}
}

// Cleared tells the player that something could not be deleted.
func Cleared(err error) error {
	if err == nil {
		return nil
	}
	log.Print("delete: ", err)
	return errors.New("certains fichiers n'ont pas pu être effacés, réessaie plus tard")
}

// LegNow returns the current flight phase, empty without a position.
func (a *Session) LegNow() string {
	e, o := a.E, a.E.Tr.Own
	if o == nil {
		return ""
	}
	p := e.Pilots["own"]
	if p == nil {
		p = &model.Pilot{}
	}
	if o.Ground {
		return groundLeg(e.F, o, p.Phase)
	}
	if leg := a.sideLeg(); leg != "" {
		return leg
	}
	return airLeg(e.F, o, p)
}

// groundLeg returns the phase of an aircraft on the ground.
func groundLeg(f *geo.Airfield, o *traffic.Track, phase string) string {
	switch {
	case o.OnRunway(f) && (phase == model.PhLineup || phase == model.PhTakeoff):
		return "depart"
	case o.OnRunway(f) && o.GS > 40 && (phase == model.PhCleared || phase == model.PhRollout || phase == model.PhPattern):
		return "finale"
	}
	return "sol"
}

// sideLeg returns the phase with the carrier or a military station heard recently, empty
// otherwise (lock held).
func (a *Session) sideLeg() string {
	e := a.E
	if e.SideLast == "" || e.Now().Sub(e.SideAt) >= config.Talk.SideLife {
		return ""
	}
	switch e.SideLast {
	case station.Marshal, station.BoatApp:
		return "approche"
	case station.Boat:
		if e.CV.Phase == carrier.CvBall {
			return "finale"
		}
		return "tour"
	case station.Awacs, station.Jtac, station.Range:
		return "mission"
	}
	return ""
}

// airLeg returns the phase of an aircraft in the air, around the airfield.
func airLeg(f *geo.Airfield, o *traffic.Track, p *model.Pilot) string {
	leg, far := nearLeg(f, o), o.Pos.Sub(f.Center()).Len()
	out := p.Phase == model.PhTakeoff || p.Phase == model.PhDep
	switch {
	case out && leg != "downwind" && leg != "base" && far < config.Review.CircuitWithin:
		return "depart"
	case leg == "final" && !out:
		return "finale"
	case leg != "" && !(p.Phase == model.PhDep && far > config.Review.LeftCircuit), p.Phase == model.PhPattern || p.Phase == model.PhCleared:
		return "tour"
	case p.Phase == model.PhInbound || p.Svc == station.Approach && !out:
		return "approche"
	}
	return "route"
}

// nearLeg returns the leg of the nearest runway end, empty outside the pattern.
func nearLeg(f *geo.Airfield, o *traffic.Track) string {
	leg, best := "", math.Inf(1)
	for _, r := range []string{f.RwyA, f.RwyB} {
		if l, d := o.Leg(f, r); l != "" && d < best && (l != "final" || d < config.Review.FinalWithin) {
			leg, best = l, d
		}
	}
	return leg
}

type RecEvent struct {
	K    string    `json:"k"` // "env", "o" you, "a" aircraft, "m" message, "r" answer, "ai" what a language model proposed, "n" reported defect
	T    float64   `json:"t"` // seconds since the start
	ID   string    `json:"id,omitempty"`
	Type string    `json:"type,omitempty"`
	Side string    `json:"side,omitempty"`
	Heli bool      `json:"heli,omitempty"` // helicopter, according to DCS
	P    []float64 `json:"p,omitempty"`    // latitude, longitude, metres, 1 on the ground, gear
	Text string    `json:"text,omitempty"`
	F    []float64 `json:"f,omitempty"` // transmitted frequencies
	On   bool      `json:"on,omitempty"`
	N    int       `json:"n,omitempty"` // number of the message, and for "ai" of the one it is about; 0 in older recordings
	Env  *RecEnv   `json:"env,omitempty"`
	Ago  float64   `json:"ago,omitempty"`  // for "m": how long before the pilot began to say it, in seconds, if known
	Read *RecRead  `json:"read,omitempty"` // for "m": what another program had understood
}

// RecRead is what another program had understood of a message, see desk.Reading.
type RecRead struct {
	Act    nlu.Act `json:"act,omitempty"`
	Intent string  `json:"intent,omitempty"`
	Sure   bool    `json:"sure,omitempty"`
}

// RecEnv is the general situation, written when it changes.
type RecEnv struct {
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

func RecPath(dir, id string) string { return store.FlightPath(dir, id, ".rec") }

// RecSave appends to the file what is waiting in memory (lock held). What could not be
// written, for example because the disk is full, waits for the next time.
func (a *Session) RecSave() {
	r := &a.Recd
	r.flush = a.E.Now()
	if r.Id == "" || r.buf.Len() == 0 && len(r.Out) == 0 {
		return
	}
	if r.buf.Len() > 0 {
		var z bytes.Buffer
		w, _ := gzip.NewWriterLevel(&z, gzip.BestCompression)
		w.Write(r.buf.Bytes())
		w.Close()
		r.Out = append(r.Out, z.Bytes()...)
		r.buf.Reset()
	}
	if os.MkdirAll(store.FlightDir(a.Dir), 0o755) != nil {
		return
	}
	f, err := os.OpenFile(RecPath(a.Dir, r.Id), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	r.Send(f)
}

// Replay: the trajectory of each session, kept next to its transcript.

func round5(v float64) float64 { return math.Round(v*1e5) / 1e5 }

// Trail records the position, called every second during a session (lock held).
func (a *Session) Trail(f *analysis.Flight, o *traffic.Track) {
	now := time.Now()
	r := f.Trail
	if r == nil {
		r = &analysis.Trail{Map: a.E.F.Map, T0: now.Format("15:04:05"), Start: now, Oth: map[string]*analysis.TrailMate{}}
		f.Trail = r
	}
	if r.Map != a.E.F.Map || now.Sub(r.At) < config.Review.TrailEvery || len(r.Own) >= config.Review.TrailPoints {
		return
	}
	// When stopped, one point every 20 seconds is enough.
	if o.Ground && o.GS < 2 && now.Sub(r.At) < config.Review.ParkedEvery {
		return
	}
	r.At = now
	s := math.Round(now.Sub(r.Start).Seconds())
	lat, lon := a.E.F.Geo(o.Pos)
	r.Own = append(r.Own, [6]float64{s, round5(lat), round5(lon), math.Round(o.AltFt), math.Round(o.GS), math.Round(o.Trk)})
	if now.Sub(r.Mate) < config.Review.MateEvery {
		return
	}
	r.Mate = now
	n := 0
	for _, t := range a.E.Tr.List() {
		if t.Pos.Sub(o.Pos).Len() > config.Review.RecordFar || t.Ground && t.GS < 2 || n >= config.Review.Mates {
			continue
		}
		m := r.Oth[t.ID]
		if m == nil {
			if len(r.Oth) >= 200 {
				continue
			}
			m = &analysis.TrailMate{Type: aircraft.Of(t.Type).Name}
			r.Oth[t.ID] = m
		}
		if len(m.P) < config.Review.TrailPoints/2 {
			lat, lon := a.E.F.Geo(t.Pos)
			m.P = append(m.P, [4]float64{s, round5(lat), round5(lon), math.Round(t.AltFt)})
		}
		n++
	}
}

func TrailPath(dir, id string) string { return store.FlightPath(dir, id, ".trail") }

func (a *Session) saveTrail(f *analysis.Flight) {
	if f.Trail == nil || len(f.Trail.Own) < 5 || len(f.Trail.Own) < f.Trail.Saved+f.Trail.Saved/50+1 || os.MkdirAll(store.FlightDir(a.Dir), 0o755) != nil {
		return
	}
	if b, err := json.Marshal(f.Trail); err == nil && store.ReplaceFile(TrailPath(a.Dir, f.ID), b) == nil {
		f.Trail.Saved = len(f.Trail.Own)
	}
}
