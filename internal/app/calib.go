package app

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
	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/station"
)

// Calibration: you read known phrases, Ogma shows which ones it understands and
// keeps the recordings on this PC. They are used to tune the recognition to your
// real voice, and to check each setting.

type calibPhrase struct{ text, intent, phase, svc string }

var calibPhrases = []calibPhrase{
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

func (p calibPhrase) shown(field, call string) string {
	return strings.NewReplacer("{field}", field, "{call}", call).Replace(p.text)
}

// check says whether Ogma understands the phrase as it was heard.
func (p calibPhrase) check(heard, call string, f *geo.Airfield) bool {
	if p.svc != "" {
		return nlu.PickOrder(nlu.OrdersOf(p.svc), nlu.PlainText(heard), 0.3) == p.intent
	}
	e := atc.New(f)
	x := e.Pilot("own", call)
	x.Phase = p.phase
	q := nlu.Parse(heard, call, e.Prior(x), f)
	return q.Score >= 0.55 && q.Intent == p.intent
}

func (a *App) calibDir() string { return store.DataPath(a.dir, "calibration") }

func (a *App) loadCalib() {
	a.calib = map[int]calibResult{}
	if b, err := os.ReadFile(store.PathIn(a.dir, "calibration", "results.json")); err == nil {
		json.Unmarshal(b, &a.calib)
	}
}

// calibView describes the calibration state for the interface (lock held).
func (a *App) calibView() map[string]any {
	type row struct {
		Text  string `json:"text"`
		Heard string `json:"heard"`
		OK    bool   `json:"ok"`
	}
	l := []row{}
	good := 0
	for i, p := range calibPhrases {
		r := a.calib[i]
		if r.OK {
			good++
		}
		l = append(l, row{p.shown(a.e.F.Name, a.cfg.Callsign), r.Heard, r.OK})
	}
	lvl := 0.0
	if a.mic != nil {
		lvl = a.mic.Level()
	}
	return map[string]any{"rows": l, "done": len(a.calib), "good": good, "rec": a.calibRec, "ready": a.rec != nil && a.mic != nil, "level": lvl, "dir": a.calibDir(), "need": tuneMin, "tuning": a.tuning, "result": a.tuneText, "tuned": a.cfg.Tune.Model != ""}
}

// calibTalk starts or ends the reading of a phrase.
func (a *App) calibTalk(n int) error {
	a.mu.Lock()
	m, rec, on := a.mic, a.rec, a.calibRec
	if m == nil || rec == nil {
		a.calibRec = 0
		a.mu.Unlock()
		return errors.New("le micro ou les voix ne sont pas prêts")
	}
	if on == 0 {
		defer a.mu.Unlock()
		if n < 0 || n >= len(calibPhrases) {
			return errors.New("phrase inconnue")
		}
		if a.talking {
			return errors.New("relâche d'abord ta touche radio")
		}
		a.calibRec = n + 1
		m.Start()
		return nil
	}
	a.calibRec = 0
	field, call, clears := a.e.F, a.cfg.Callsign, a.calibClears
	a.mu.Unlock()
	pcm := m.Stop()
	if len(pcm) < desktop.MicRate*7/10 {
		return errors.New("trop court, recommence")
	}
	text := strings.TrimSpace(rec.Transcribe(pcm, desktop.MicRate))
	if text == "" {
		return errors.New("rien entendu, vérifie le micro")
	}
	if locked(a, func() bool { return a.calibClears != clears }) {
		return nil
	}
	p := calibPhrases[on-1]
	if err := os.MkdirAll(a.calibDir(), 0o755); err != nil {
		return err
	}
	take := store.PathIn(a.dir, "calibration", strconv.Itoa(on)+".wav")
	if err := os.WriteFile(take, voice.Wav(pcm, desktop.MicRate), 0o644); err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.calibClears != clears { // everything was deleted while Ogma was listening again
		return cleared(store.RemoveIn(a.dir, "calibration", filepath.Base(take)))
	}
	a.calib[on-1] = calibResult{p.shown(field.Name, call), text, p.check(text, call, field)}
	b, _ := json.MarshalIndent(a.calib, "", "  ")
	return store.ReplaceFile(store.PathIn(a.dir, "calibration", "results.json"), b)
}

// calibClear deletes the calibration recordings (lock held).
func (a *App) calibClear() error {
	a.calib = map[int]calibResult{}
	a.calibClears++
	if a.calibRec > 0 { // the phrase being read goes too
		a.calibRec = 0
		if a.mic != nil {
			a.mic.Stop()
		}
	}
	l := []string{"results.json"}
	for i := range calibPhrases {
		l = append(l, strconv.Itoa(i+1)+".wav")
	}
	return cleared(store.RemoveIn(a.dir, "calibration", l...))
}
