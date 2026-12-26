package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Calibrage : tu lis des phrases connues, Ogma montre lesquelles il comprend et
// garde les enregistrements sur ce PC. Ils servent à régler la reconnaissance
// sur ta vraie voix, et à vérifier chaque réglage.

type calibPhrase struct{ text, intent, phase, svc string }

var calibPhrases = []calibPhrase{
	{"{field} Ground, {call}, radio check", "radiocheck", phNew, ""},
	{"{call}, request start-up", "startup", phNew, ""},
	{"{call}, request taxi", "taxi", phStart, ""},
	{"{field} Tower, {call}, ready for departure", "ready", phHold, ""},
	{"{call}, holding short, request takeoff", "takeoff", phHold, ""},
	{"{call}, airborne", "airborne", phTakeoff, ""},
	{"{call}, leaving your frequency", "leave", phDep, ""},
	{"{field} Approach, {call}, 20 miles north, inbound for landing", "inbound", phNew, ""},
	{"{call}, request vectors for visual approach", "vectors", phInbound, ""},
	{"{call}, request ILS approach", "ifr", phInbound, ""},
	{"{call}, established on the localizer", "final", phInbound, ""},
	{"{call}, downwind, full stop", "downwind", phPattern, ""},
	{"{call}, turning base, three greens", "base", phPattern, ""},
	{"{call}, on final", "final", phPattern, ""},
	{"{call}, going around", "goaround", phCleared, ""},
	{"{call}, runway vacated", "vacated", phRollout, ""},
	{"{call}, traffic in sight", "sight", phInbound, ""},
	{"{call}, say altimeter", "altimeter", phNew, ""},
	{"{call}, squawk ident", "squawking", phEnroute, ""},
	{"{call}, request military control, tactical", "regime", phEnroute, ""},
	{"{call}, operations complete", "opsdone", phEnroute, ""},
	{"Magic, {call}, bogey dope", "dope", "", svcAwacs},
	{"Magic, {call}, picture", "picture", "", svcAwacs},
	{"Marshal, {call}, inbound for recovery", "inbound", "", svcMarshal},
	{"{call}, see you at ten", "see10", "", svcMarshal},
	{"{call}, Hornet ball", "ball", "", svcBoat},
}

type calibResult struct {
	Text  string `json:"text"`  // phrase à lire
	Heard string `json:"heard"` // ce que la reconnaissance a écrit
	OK    bool   `json:"ok"`    // demande comprise
}

func (p calibPhrase) shown(field, call string) string {
	return strings.NewReplacer("{field}", field, "{call}", call).Replace(p.text)
}

// check dit si Ogma comprend la phrase telle qu'elle a été entendue.
func (p calibPhrase) check(heard, call string, f *Airfield) bool {
	if p.svc != "" {
		return pickOrder(ordersOf(p.svc), plainText(heard), 0.3) == p.intent
	}
	e := newEngine(f)
	x := e.Pilot("own", call)
	x.Phase = p.phase
	q := parse(heard, call, e.prior(x), f)
	return q.Score >= 0.55 && q.Intent == p.intent
}

func (a *App) calibDir() string { return filepath.Join(a.dir, "calibrage") }

func (a *App) loadCalib() {
	a.calib = map[int]calibResult{}
	if b, err := os.ReadFile(filepath.Join(a.calibDir(), "resultats.json")); err == nil {
		json.Unmarshal(b, &a.calib)
	}
}

// calibView décrit l'état du calibrage pour l'interface (verrou tenu).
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

// calibTalk commence ou termine la lecture d'une phrase.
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
	field, call := a.e.F, a.cfg.Callsign
	a.mu.Unlock()
	pcm := m.Stop()
	if len(pcm) < micRate*7/10 {
		return errors.New("trop court, recommence")
	}
	text := strings.TrimSpace(rec.Transcribe(pcm, micRate))
	if text == "" {
		return errors.New("rien entendu, vérifie le micro")
	}
	p := calibPhrases[on-1]
	if err := os.MkdirAll(a.calibDir(), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(a.calibDir(), strconv.Itoa(on)+".wav"), wav(pcm, micRate), 0o644); err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.calib[on-1] = calibResult{p.shown(field.Name, call), text, p.check(text, call, field)}
	b, _ := json.MarshalIndent(a.calib, "", "  ")
	return replaceFile(filepath.Join(a.calibDir(), "resultats.json"), b)
}

// calibClear efface les enregistrements du calibrage (verrou tenu).
func (a *App) calibClear() error {
	a.calib = map[int]calibResult{}
	for i := range calibPhrases {
		os.Remove(filepath.Join(a.calibDir(), strconv.Itoa(i+1)+".wav"))
	}
	os.Remove(filepath.Join(a.calibDir(), "resultats.json"))
	return nil
}
