// Package voices listens to the microphone, speaks, and adjusts to the player's voice.
package voices

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"ogma/internal/adapter/desktop"
	"ogma/internal/adapter/store"
	"ogma/internal/adapter/voice"
	"ogma/internal/app/core"
	"ogma/internal/app/logs"
	"ogma/internal/config"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
)

var CalibPhrases = []CalibPhrase{
	{"{field} Ground, {call}, radio check", "radiocheck", model.PhNew, ""},
	{"{call}, request start-up", "startup", model.PhNew, ""},
	{"{call}, request taxi", "taxi", model.PhStart, ""},
	{"{field} Tower, {call}, ready for departure", "ready", model.PhHold, ""},
	{"{call}, holding short, request takeoff", "takeoff", model.PhHold, ""},
	{"{call}, airborne", "airborne", model.PhTakeoff, ""},
	{"{call}, leaving your frequency", "leave", model.PhDep, ""},
	{"{field} Approach, {call}, 20 miles north, inbound for landing", "inbound", model.PhNew, ""},
	{"{call}, request vectors for visual approach", "vectors", model.PhInbound, ""},
	{"{call}, request ILS approach", "ifr", model.PhInbound, ""},
	{"{call}, established on the localizer", "final", model.PhInbound, ""},
	{"{call}, downwind, full stop", "downwind", model.PhPattern, ""},
	{"{call}, turning base, three greens", "base", model.PhPattern, ""},
	{"{call}, on final", "final", model.PhPattern, ""},
	{"{call}, going around", "goaround", model.PhCleared, ""},
	{"{call}, runway vacated", "vacated", model.PhRollout, ""},
	{"{call}, traffic in sight", "sight", model.PhInbound, ""},
	{"{call}, say altimeter", "altimeter", model.PhNew, ""},
	{"{call}, squawk ident", "squawking", model.PhEnroute, ""},
	{"{call}, request military control, tactical", "regime", model.PhEnroute, ""},
	{"{call}, operations complete", "opsdone", model.PhEnroute, ""},
	{"Magic, {call}, bogey dope", "dope", "", station.Awacs},
	{"Magic, {call}, picture", "picture", "", station.Awacs},
	{"Marshal, {call}, inbound for recovery", "inbound", "", station.Marshal},
	{"{call}, see you at ten", "see10", "", station.Marshal},
	{"{call}, Hornet ball", "ball", "", station.Boat},
}

type calibResult struct {
	Text  string `json:"text"`  // phrase to read
	Heard string `json:"heard"` // what the recognition wrote
	OK    bool   `json:"ok"`    // request understood
}

func (a *Calibration) CalibDir() string { return store.DataPath(a.Dir, "calibration") }

func (a *Calibration) LoadCalib() {
	a.Calib = map[int]calibResult{}
	if b, err := os.ReadFile(store.PathIn(a.Dir, "calibration", "results.json")); err == nil {
		json.Unmarshal(b, &a.Calib)
	}
}

// CalibView describes the calibration state for the interface (lock held).
func (a *Calibration) CalibView() map[string]any {
	type row struct {
		Text  string `json:"text"`
		Heard string `json:"heard"`
		OK    bool   `json:"ok"`
	}
	l := []row{}
	good := 0
	for i, p := range CalibPhrases {
		r := a.Calib[i]
		if r.OK {
			good++
		}
		l = append(l, row{p.Shown(a.E.F.Name, a.Cfg.Callsign), r.Heard, r.OK})
	}
	lvl := 0.0
	if a.Mic != nil {
		lvl = a.Mic.Level()
	}
	return map[string]any{"rows": l, "done": len(a.Calib), "good": good, "rec": a.CalibRec, "ready": a.Rec != nil && a.Mic != nil, "level": lvl, "dir": a.CalibDir(), "need": config.Voice.TuneFrom, "tuning": a.tuning, "result": a.TuneText, "tuned": a.Cfg.Tune.Model != ""}
}

// reading is a phrase that has just been read, with what it takes to check it.
type reading struct {
	n      int // phrase, starting at 1
	mic    core.Microphone
	rec    core.Recogniser
	field  *geo.Airfield
	call   string
	clears int
}

// calibKey starts the reading of phrase n, or ends the one under way and returns it.
func (a *Calibration) calibKey(n int) (*reading, error) {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	on := a.CalibRec
	a.CalibRec = 0
	switch {
	case a.Mic == nil || a.Rec == nil:
		return nil, errors.New("le micro ou les voix ne sont pas prêts")
	case on > 0:
		return &reading{on, a.Mic, a.Rec, a.E.F, a.Cfg.Callsign, a.calibClears}, nil
	case n < 0 || n >= len(CalibPhrases):
		return nil, errors.New("phrase inconnue")
	case a.Talking:
		return nil, errors.New("relâche d'abord ta touche radio")
	}
	a.CalibRec = n + 1
	a.Mic.Start()
	return nil, nil
}

// CalibTalk starts or ends the reading of a phrase.
func (a *Calibration) CalibTalk(n int) error {
	r, err := a.calibKey(n)
	if r == nil {
		return err
	}
	pcm := r.mic.Stop()
	if len(pcm) < desktop.MicRate*7/10 {
		return errors.New("trop court, recommence")
	}
	text := strings.TrimSpace(r.rec.Transcribe(pcm, desktop.MicRate))
	if text == "" {
		return errors.New("rien entendu, vérifie le micro")
	}
	if core.Locked(a.State, func() bool { return a.calibClears != r.clears }) {
		return nil
	}
	p := CalibPhrases[r.n-1]
	if err := os.MkdirAll(a.CalibDir(), 0o755); err != nil {
		return err
	}
	take := store.PathIn(a.Dir, "calibration", strconv.Itoa(r.n)+".wav")
	if err := os.WriteFile(take, voice.Wav(pcm, desktop.MicRate), 0o644); err != nil {
		return err
	}
	a.Mu.Lock()
	defer a.Mu.Unlock()
	if a.calibClears != r.clears { // everything was deleted while Ogma was listening again
		return logs.Cleared(store.RemoveIn(a.Dir, "calibration", filepath.Base(take)))
	}
	a.Calib[r.n-1] = calibResult{p.Shown(r.field.Name, r.call), text, p.Check(text, r.call, r.field)}
	b, _ := json.MarshalIndent(a.Calib, "", "  ")
	return store.ReplaceFile(store.PathIn(a.Dir, "calibration", "results.json"), b)
}

// CalibClear deletes the calibration recordings (lock held).
func (a *Calibration) CalibClear() error {
	a.Calib = map[int]calibResult{}
	a.calibClears++
	if a.CalibRec > 0 { // the phrase being read goes too
		a.CalibRec = 0
		if a.Mic != nil {
			a.Mic.Stop()
		}
	}
	l := []string{"results.json"}
	for i := range CalibPhrases {
		l = append(l, strconv.Itoa(i+1)+".wav")
	}
	return logs.Cleared(store.RemoveIn(a.Dir, "calibration", l...))
}
