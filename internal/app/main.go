package app

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"ogma/assets"
	"ogma/internal/adapter/dcs"
	"ogma/internal/adapter/desktop"
	"ogma/internal/adapter/mission"
	"ogma/internal/adapter/online"
	"ogma/internal/adapter/store"
	"ogma/internal/adapter/voice"
	"ogma/internal/app/core"
	"ogma/internal/app/logs"
	"ogma/internal/app/party"
	"ogma/internal/app/play"
	"ogma/internal/app/radio"
	"ogma/internal/app/voices"
	"ogma/internal/app/web"
	"ogma/internal/domain/analysis"
	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/atc/tactical"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/sim"
	"ogma/internal/domain/station"
)

// emptyApp connects the parts, without any data.
func emptyApp() *App {
	a := wire(&core.State{})
	a.Friends = a.Sharing.Linked
	a.Mode, a.Reapply, a.Phone.Obey, a.Phone.Describe = a.Sharing.Sharing, a.Settings.Apply, a.command, a.state
	a.Sharing.Above = struct {
		*radio.Control
		*radio.Radio
		*voices.Voices
	}{a.Control, a.Radio, a.Voices}
	a.Noted = func(who, text string) {
		if who == "atc" || who == "moi" {
			a.Session.Note(who, text, nil)
		}
		if who == "atc" {
			a.Recorder.RecReply(text)
		}
	}
	return a
}

func newApp(dir string) *App {
	store.MigrateData(dir)
	if b, err := os.ReadFile(filepath.Join(dir, "procedures.txt")); err == nil { // added by the pilot
		nlu.UseLocal(string(b))
	}
	a := emptyApp()
	a.Dir, a.E, a.Sim = dir, atc.New(geo.Batumi), sim.New(geo.Batumi)
	a.SrsPort, a.Finder.Kick, a.TxRadio = 7082, make(chan struct{}, 1), -1
	a.Speech, a.VoiceOK, a.Link.TacStatus = make(chan core.Speech, 20), "absente", "désactivé"
	a.Scores.Book = tactical.LoadBook(store.DataFile(dir, "range.json"))
	a.Logbooks.Lb = analysis.LoadLogbook(store.DataFile(dir, "logbook.json"))
	a.Squads.Mine = party.LoadSquad(dir)
	a.Campaigns.Current = play.LoadCampaign(dir)
	a.Panel.Window = dcs.LoadPanel(dir)
	a.E.Ranges.Book = a.Scores.Book
	a.E.Light = func(color, mean string) {
		text := "Signal de la tour : " + color + ", " + mean + "."
		a.Add("info", text, "")
		a.Subtitle(a.SubTr("Tour"), a.SubTr("Signal")+" "+a.SubTr(color)+" : "+a.SubTr(mean), 'a', 12*time.Second)
	}
	a.E.Out = func(p *model.Pilot, text string) {
		if a.Standby() {
			return // another Ogma controls
		}
		if a.Control.Propose(nil, a.E, p, text) {
			return // a person holds this position
		}
		a.Radio.Emit(p, text)
	}
	a.E.Lost = func(p *model.Pilot) {
		if now := time.Now(); now.Sub(a.Missed) > 20*time.Second {
			a.Missed = now
			a.Add("info", a.E.Station(p, p.Svc)+" t'a répondu, mais tu es "+desk.TooFar+".", "")
		}
	}
	a.E.Grade = func(p *model.Pilot, g model.Grade) {
		if a.Crew.Duty.Quiet {
			return // copilot phrase
		}
		a.Reviews.Graded(g)
		if r := a.Exercises.Run; r != nil && !r.Over {
			r.N, r.Sum = r.N+1, r.Sum+g.Score
		}
	}
	a.E.Miss = func(p *model.Pilot, heard, norm string) {
		if !a.Crew.Duty.Quiet {
			a.Last.Missed = true
		}
		f, err := os.OpenFile(store.DataPath(a.Dir, "not-understood.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			return
		}
		defer f.Close()
		b, _ := json.Marshal(map[string]string{"date": time.Now().Format(time.RFC3339), "phase": p.Phase, "entendu": heard, "normalise": norm})
		f.Write(append(b, '\n'))
	}
	a.E.Teach = a.Lessons.TaughtBy
	a.Lessons.StartLessons()
	a.Defects.List = logs.ReadDefects(a.Defects.DefectFile())
	a.Plans.LoadPlans()
	a.LoadSeen()
	a.Settings.Load()
	a.Calibration.LoadCalib()
	a.Sim = sim.New(a.E.F)
	a.Field.Shown = a.E.F
	return a
}

// teach updates the prompted phrase, in the window and in the game.
func (a *App) teach(now time.Time) {
	h := model.Hint{}
	if a.Cfg.School {
		h = a.E.Coach.Hint(a.Own())
	}
	if h.Why != a.hint.Why {
		a.hintAt = now
	}
	a.hint = h
	// In the game: once per step, after the ATC message.
	if h.Say != "" && !a.hintAt.IsZero() && now.Sub(a.hintAt) > time.Second && a.RxSvc == "" && len(a.Speech) == 0 && !a.Talking {
		a.hintAt = time.Time{}
		a.Subtitle("", a.SubTr("À dire : "+h.Say), 'g', 9*time.Second)
	}
}

func (a *App) ticks() {
	last, sec := time.Now(), time.Time{}
	for now := range time.Tick(250 * time.Millisecond) {
		a.Mu.Lock()
		dt := min(now.Sub(last).Seconds(), 1)
		last = now
		if a.Cfg.Source == "sim" {
			if a.Sim.F != a.E.F {
				a.Sim.Move(a.E.F)
			}
			a.Sim.Step(dt, a.E.Pilots["own"])
			a.Sim.Feed(a.E, now)
		} else {
			a.E.Tr.SeesOthers = a.WorldOK && now.Sub(a.LastWorld) < 5*time.Second || now.Sub(a.LastTac) < 5*time.Second || a.Sharing.Sh != nil && a.Sharing.Sh.Shared > 0
		}
		if now.Sub(sec) >= time.Second {
			sec = now
			a.Scores.ScoreTick(now)
			a.Recorder.RecTick(now)
			a.Wingmates.IaTick(now)
			if !a.Paused && !a.Standby() {
				a.E.Tick()
			}
			if a.Cfg.Source == "dcs" && a.Cfg.Field == "" && a.E.Vectors.Follow() {
				a.Cfg.Runway = ""
			}
			a.Field.FieldChanged()
			a.teach(now)
			a.Field.LookTick(now)
			a.Panel.PanelTick(now)
			a.Reviews.LoadTick(now)
			a.Control.ControlTick(now)
			a.Coach.CoachTick(a.E.Tr.Own, now)
			if en, fr := a.E.Transition(a.Own()); en != "" && a.Crew.RemindsTransition() {
				a.Bord(radio.ByCopilot, en, fr)
			}
			if !a.Paused {
				a.Crew.CopilotTick(now)
				a.Crew.MarshalTick(now)
			}
			a.Exercises.WatchExercise(now)
			a.Logbooks.LogTick(now)
			a.Campaigns.CampTick(now)
			if a.Sharing.Sh != nil {
				a.Sharing.Sh.Tick(now)
			}
			if now.Second()%10 == 0 {
				a.Session.SaveFlight()
			}
		}
		a.Reviews.WatchFlight()
		if a.DcsLive && now.Sub(a.Link.LastDCS) > core.DcsTimeout {
			a.DcsLive = false
			if a.Paused = a.DcsRunning && a.Cfg.Source == "dcs"; !a.Paused {
				a.Add("info", "DCS déconnecté. Ogma se reconnectera tout seul.", "")
			}
		}
		if a.TacLive && now.Sub(a.Link.LastTacSeen) > core.DcsTimeout {
			a.TacLive = false
			if !a.DcsLive {
				a.Add("info", "DCS déconnecté. Ogma se reconnectera tout seul.", "")
			}
		}
		a.Mu.Unlock()
	}
}

func (a *App) state(since int) map[string]any {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	var l []core.Entry
	for _, x := range a.Log {
		if x.N > since {
			l = append(l, x)
		}
	}
	tr := []core.Point{}
	for _, t := range a.E.Tr.List() {
		tr = append(tr, core.ToPoint(t, t.Type))
	}
	ships := []core.Point{}
	for _, t := range a.E.Tr.Ships {
		if model.ReCarrier.MatchString(t.Type) {
			ships = append(ships, core.ToPoint(t, strings.ReplaceAll(t.Type, "_", "-")))
		}
	}
	var own any
	if a.E.Tr.Own != nil {
		own = core.ToPoint(a.E.Tr.Own, a.Cfg.Callsign)
	}
	color, dcs, help := a.Rights.DcsState()
	p := a.Own()
	arr, dep := a.E.Runways()
	lvl := 0.0
	if a.Mic != nil {
		lvl = a.Mic.Level()
	}
	return map[string]any{"version": online.Version, "log": l, "last": a.N, "traffic": tr, "ships": ships, "own": own, "dcs": dcs, "dcsColor": color, "dcsHelp": help, "hooked": a.Hooked, "sees": a.E.Tr.SeesOthers, "tacview": a.Link.TacStatus,
		"online": a.Updates.OnlineView(), "phone": a.Phone.PhoneView(), "check": a.Crew.CheckView(), "copilot": a.Cfg.Copilot, "awacs": a.E.SideName(station.Awacs), "mission": a.Campaigns.MissionView(), "subs": a.OverlayText(), "ia": a.Wingmates.IaText(), "hint": a.hint, "zones": a.Areas.ZoneView(), "ex": a.Exercises.ExerciseView(), "path": a.pathView(), "shared": a.Sharing.SharedView(), "voice": a.VoiceOK, "dl": a.Dl, "mic": a.MicErr, "level": lvl, "talking": a.Talking, "ptt": a.Settings.PttName, "joy": a.Settings.JoyName, "joys": desktop.Joys.Names(), "capture": a.Voices.Capture, "phase": p.Phase, "rwy": p.Rwy,
		"tac": a.Raid.TacView(), "shut": a.E.ShutView(), "arr": arr, "dep": dep, "wind": model.Trim(a.E.WindText()), "qnh": model.Trim(a.E.QnhText()), "trans": a.E.TransView(), "rights": a.Rights.RightsView(time.Now()), "wx": model.Trim(a.E.WxText()), "source": a.Cfg.Source, "field": core.FieldView(a.E, a.E.F, p), "look": a.Field.LookView(), "radio": a.RadioView(), "defects": len(a.Defects.List), "learned": nlu.Learned.Count(), "diag": a.Reports.Diagnose(time.Now())}
}

// fieldView describes the active airfield for the interface map. pathView is the
// route given by ATC: taxi route on the ground or heading in flight.
func (a *App) pathView() map[string]any {
	e := a.E
	p, o := e.Pilots["own"], e.Tr.Own
	l := [][2]float64{}
	at := func(v geo.Vec) { l = append(l, [2]float64{v.X / geo.Nm, v.Y / geo.Nm}) }
	if p != nil && o != nil {
		switch {
		case o.Ground && p.Hold != nil && p.Phase == model.PhTaxi:
			for _, v := range p.Hold.Path {
				at(v)
			}
		case !o.Ground && p.Vector && p.VecHdg >= 0:
			at(o.Pos)
			at(o.Pos.Add(geo.DirVec(p.VecHdg).Mul(10 * geo.Nm)))
		case !o.Ground && e.F.Point(p.Via) != nil:
			at(o.Pos)
			at(e.F.Point(p.Via).Pos)
		}
	}
	near := []map[string]any{}
	for _, f := range geo.Fields {
		if f.Map == e.F.Map && f != e.F.Main() {
			if v := e.FieldPos(f); v.Len() < 200*geo.Nm {
				near = append(near, map[string]any{"name": f.Name, "x": v.X / geo.Nm, "y": v.Y / geo.Nm})
			}
		}
	}
	return map[string]any{"l": l, "fields": near}
}

// lookField shows another airfield without touching the one ATC follows.
func (a *App) lookField(id string) map[string]any {
	m, n, _ := strings.Cut(id, "|")
	f := geo.FieldNamed(m, n)
	if f == nil {
		return map[string]any{"error": "terrain inconnu"}
	}
	a.Mu.Lock()
	defer a.Mu.Unlock()
	e := a.E
	if f != e.F {
		e = atc.New(f)
	}
	v := core.FieldView(e, f, &model.Pilot{})
	ils := []string{}
	for _, s := range f.Strips {
		for _, r := range []string{s.RwyA, s.RwyB} {
			x := r
			if i := s.ILS(r); i != "" {
				x += " (ILS " + i + ")"
			}
			ils = append(ils, x)
		}
	}
	v["ilsText"] = strings.Join(ils, ", ")
	return v
}

func (a *App) setup() map[string]any {
	in, out := desktop.AudioDevices()
	prof := []map[string]any{}
	for _, d := range dcs.DcsProfiles() {
		prof = append(prof, map[string]any{"path": d, "ok": dcs.HookInstalled(d)})
	}
	size := map[string]int64{}
	for _, m := range []string{"precis", "leger", "francais"} {
		for _, k := range voice.VoicePacks(m) {
			if !voice.Packs[k].Ready(a.Dir) {
				size[m] += voice.Packs[k].Size
			}
		}
	}
	type item struct {
		Map  string `json:"map"`
		Name string `json:"name"`
	}
	var list []item
	for _, f := range geo.Fields {
		list = append(list, item{f.Map, f.Name})
	}
	a.Mu.Lock()
	defer a.Mu.Unlock()
	return map[string]any{"config": a.Cfg, "in": in, "out": out, "profiles": prof, "download": size, "fields": list, "dir": a.Dir}
}

// setConfig applies the settings received from the window and returns the old and new ones.
func (a *App) setConfig(raw []byte) (old, n core.Config, err error) {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	old = a.Cfg
	a.Cfg.Boards = slices.Clone(old.Boards) // copies of the settings are read without the lock
	if err := json.Unmarshal(raw, &a.Cfg); err != nil {
		a.Cfg = old
		return old, old, err
	}
	a.Cfg.Tune, a.Cfg.Auth = old.Tune, old.Auth // set on their own pages
	if a.Cfg.Field != old.Field {
		a.Field.Called, a.Cfg.Runway = false, ""
	}
	a.Settings.Apply()
	a.Lessons.LessonSet()
	a.Save()
	n = a.Cfg
	if (n.Callsign != old.Callsign || n.Awacs != old.Awacs) && a.Rec != nil {
		a.Rec.Expect(a.E.Words())
	}
	if n.Source != old.Source {
		a.Settings.Reset()
		if n.Source == "sim" {
			a.Sim = sim.New(a.E.F)
		}
	}
	switch {
	case n.Shared && (!old.Shared || n.Group != old.Group || n.Group && (n.GroupCode != old.GroupCode || n.GroupAddr != old.GroupAddr)):
		a.Finder.JoinSRS()
	case n.Shared != old.Shared || n.Shared && n.SrsAddr != old.SrsAddr:
		a.Sharing.Joining = false
		a.Sharing.SetShared()
	}
	if n.WithDCS != old.WithDCS {
		if err := a.Panel.SetWithDCS(); err != nil {
			a.Cfg.WithDCS = false
			a.Save()
			a.Panel.SetWithDCS()
			a.Add("info", "Ogma ne peut pas démarrer avec DCS : "+err.Error()+".", "")
		}
	}
	if n.Phone != old.Phone {
		a.Phone.SetPhone()
	}
	if n.TacviewOn != old.TacviewOn || n.Tacview != old.Tacview || n.TacviewPw != old.TacviewPw {
		a.Link.StartTacview()
	}
	return old, n, nil
}

func (a *App) command(body []byte) error {
	var c struct {
		Cmd, Arg string
		Config   json.RawMessage
	}
	if err := json.Unmarshal(body, &c); err != nil {
		return err
	}
	switch c.Cmd {
	case "say":
		if t := strings.TrimSpace(c.Arg); t != "" {
			a.Voices.Hear(strings.ToValidUTF8(t[:min(len(t), 400)], ""), "écrit")
		}
	case "defaut":
		a.Mu.Lock()
		defer a.Mu.Unlock()
		if err := a.Defects.NoteDefect(c.Arg, false); err != nil {
			return err
		}
		a.LogLine("info", "Défaut noté.", "")
	case "appris-oublie":
		a.Lessons.ForgetLesson(c.Arg)
	case "appris-envoye":
		a.Lessons.LessonsSent(c.Arg == "non")
	case "defauts-zero":
		a.Mu.Lock()
		defer a.Mu.Unlock()
		return a.Defects.ClearDefects()
	case "controle":
		a.Mu.Lock()
		defer a.Mu.Unlock()
		return a.Control.ControlCmd(c.Arg)
	case "vu":
		a.Under(a.MarkSeen)
	case "check":
		a.Under(func() { a.Crew.CheckCmd(c.Arg) })
	case "mission-stop":
		a.Under(func() { a.E.Tasks.Mission = nil })
	case "config":
		old, n, err := a.setConfig(c.Config)
		if err != nil {
			return err
		}
		if n.Mic != old.Mic {
			a.Voices.OpenMic()
		}
		if n.Model != old.Model || n.Lang != old.Lang {
			go a.Voices.Voices(false)
		}
	case "srs-suivre":
		a.Under(a.Finder.JoinSRS)
	case "reset":
		a.Under(a.Settings.Reset)
	case "place":
		a.Under(func() {
			a.Settings.Reset()
			if a.Sim.F != a.E.F {
				a.Sim.Move(a.E.F)
			}
			npc := a.Sim.NPC
			a.Sim.Place(c.Arg)
			a.Sim.NPC = npc
		})
	case "scenario":
		a.Under(func() { a.Sim.Scenario(c.Arg) })
	case "download":
		go a.Voices.Voices(true)
	case "capture":
		a.Mu.Lock()
		defer a.Mu.Unlock()
		if a.Voices.Capture != "" || c.Arg != "key" && c.Arg != "joy" {
			return nil
		}
		a.Voices.Capture = c.Arg
		go func() {
			time.Sleep(300 * time.Millisecond)
			scan := desktop.ScanKey
			if c.Arg == "joy" {
				scan = desktop.ScanJoy
			}
			p, ok := scan(time.Now().Add(10 * time.Second))
			for ok && desktop.Pressed(p) {
				time.Sleep(15 * time.Millisecond)
			}
			a.Mu.Lock()
			defer a.Mu.Unlock()
			a.Voices.Capture = ""
			if !ok {
				if c.Arg == "joy" {
					a.Add("info", "Aucun bouton de joystick détecté.", "")
				}
				return
			}
			if c.Arg == "joy" {
				a.Cfg.JoyPTT = p
			} else {
				a.Cfg.PTT = p
			}
			a.Settings.Apply()
			a.Save()
		}()
	case "unbind":
		a.Mu.Lock()
		defer a.Mu.Unlock()
		if c.Arg == "joy" {
			a.Cfg.JoyPTT = desktop.PTT{}
		} else {
			a.Cfg.PTT = desktop.PTT{}
		}
		a.Settings.Apply()
		a.Save()
	case "installall":
		l := dcs.DcsProfiles()
		if len(l) == 0 {
			return fmt.Errorf("aucun profil DCS trouvé dans Parties enregistrées")
		}
		for _, d := range l {
			if err := dcs.InstallHook(d); err != nil {
				return err
			}
		}
		a.Mu.Lock()
		defer a.Mu.Unlock()
		return a.Panel.SetWithDCS()
	case "install", "uninstall":
		for _, d := range dcs.DcsProfiles() {
			if d == c.Arg {
				if c.Cmd == "install" {
					if err := dcs.InstallHook(d); err != nil {
						return err
					}
					a.Mu.Lock()
					defer a.Mu.Unlock()
					return a.Panel.SetWithDCS()
				}
				return dcs.UninstallHook(d)
			}
		}
		return fmt.Errorf("profil DCS introuvable")
	case "calibrer":
		n := -1
		fmt.Sscan(c.Arg, &n)
		return a.Calibration.CalibTalk(n)
	case "calibrer-regler":
		return a.Calibration.TuneVoice()
	case "calibrer-normal":
		a.Under(func() {
			a.Cfg.Tune, a.Calibration.TuneText = voice.Tune{}, "Réglage normal repris."
			a.Save()
		})
		go a.Voices.Voices(false)
		return nil
	case "calibrer-zero":
		a.Mu.Lock()
		defer a.Mu.Unlock()
		return a.Calibration.CalibClear()
	case "sous-titre":
		a.Mu.Lock()
		defer a.Mu.Unlock()
		if !a.OverlayLive() {
			return fmt.Errorf("les sous-titres ne sont pas actifs dans DCS")
		}
		a.Subtitle(a.E.F.Name+" Tower", "Colt 1-1, wind calm, runway 13, cleared for take-off.", 'a', 6*time.Second)
	case "atis":
		a.Mu.Lock()
		defer a.Mu.Unlock()
		if a.Syn == nil {
			return fmt.Errorf("les voix ne sont pas encore téléchargées")
		}
		a.Recorded.AtisAsk, a.Recorded.AtisSaid = !a.Recorded.AtisAsk, ""
	case "exercice":
		a.Mu.Lock()
		defer a.Mu.Unlock()
		return a.Exercises.StartExercise(c.Arg)
	case "chercher-maj":
		return a.Updates.LookOnline()
	case "mettre-a-jour":
		return a.Updates.Upgrade()
	case "codes":
		var n model.Auth
		if err := json.Unmarshal(c.Config, &n); err != nil {
			return err
		}
		a.Mu.Lock()
		defer a.Mu.Unlock()
		return a.Codes.SetAuth(n)
	case "codes-nouveaux":
		a.Mu.Lock()
		defer a.Mu.Unlock()
		return a.Codes.SetAuth(tactical.NewAuth(a.Cfg.Auth))
	case "codes-planche":
		return a.Codes.WriteAuthBoard()
	case "raid":
		a.Mu.Lock()
		defer a.Mu.Unlock()
		return a.Raid.RaidCmd(c.Arg)
	case "piste":
		a.Mu.Lock()
		defer a.Mu.Unlock()
		a.E.ToggleRwy()
	case "kneeboard":
		return a.Boards.WriteBoards(c.Arg)
	case "kneeboard-zero":
		return a.Boards.ClearBoards(c.Arg == "codes")
	case "vols-zero":
		a.Mu.Lock()
		defer a.Mu.Unlock()
		return a.Reviews.ClearFlights()
	case "carnet-zero":
		a.Mu.Lock()
		defer a.Mu.Unlock()
		a.Logbooks.Lb.L = nil
		a.Logbooks.Lb.Save()
	case "ecouter":
		return a.Voices.Listen(c.Arg)
	case "show":
		go showUI(a.Dir)
	case "radios":
		go showRadios(a.Dir)
	case "quit":
		go func() { time.Sleep(200 * time.Millisecond); core.Exit() }()
	default:
		return fmt.Errorf("commande inconnue")
	}
	return nil
}

func (a *App) serve(l net.Listener) {
	mux := http.NewServeMux()
	// Only Ogma's own page may talk to the program.
	guard := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Host != core.UiAddr || r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+core.UiAddr {
				http.Error(w, "refusé", 403)
				return
			}
			w.Header().Set("Cache-Control", "no-store")
			h(w, r)
		}
	}
	js := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("GET /{$}", guard(func(w http.ResponseWriter, r *http.Request) {
		a.InUI(w, core.WindowPage(), "", false)
	}))
	mux.HandleFunc("GET /radios", guard(func(w http.ResponseWriter, r *http.Request) {
		a.InUI(w, assets.Radios, "", false)
	}))
	mux.HandleFunc("GET /api/radios", guard(func(w http.ResponseWriter, r *http.Request) {
		js(w, core.Locked(a.State, a.RadioView))
	}))
	mux.HandleFunc("GET /logo.svg", guard(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Write(assets.Logo)
	}))
	page := func(b []byte) http.HandlerFunc {
		return guard(func(w http.ResponseWriter, r *http.Request) {
			a.InUI(w, b, "", false)
		})
	}
	mux.HandleFunc("GET /i18n.js", guard(a.ServeI18n))
	mux.HandleFunc("GET /guide", guard(func(w http.ResponseWriter, r *http.Request) {
		var n string
		var fr bool
		a.Under(func() { n, fr = a.E.SideName(station.Awacs), a.UiLang() == "fr" })
		b := assets.Guide
		if fr {
			b = bytes.ReplaceAll(b, []byte("Magic"), []byte(n))
		}
		a.InUI(w, b, n, false)
	}))
	mux.HandleFunc("GET /calibrage", page(assets.Calibration))
	mux.HandleFunc("GET /api/calib", guard(func(w http.ResponseWriter, r *http.Request) {
		js(w, core.Locked(a.State, a.Calibration.CalibView))
	}))
	mux.HandleFunc("GET /codes", page(assets.Codes))
	mux.HandleFunc("GET /api/codes", guard(func(w http.ResponseWriter, r *http.Request) {
		js(w, core.Locked(a.State, a.Codes.AuthView))
	}))
	mux.HandleFunc("GET /debrief", page(assets.Debrief))
	mux.HandleFunc("GET /rejeu", page(assets.Replay))
	mux.HandleFunc("GET /controle", page(assets.Control))
	mux.HandleFunc("GET /mission", page(assets.MissionBuilder))
	mux.HandleFunc("GET /api/mission/choix", guard(func(w http.ResponseWriter, r *http.Request) { js(w, mission.CreateLists()) }))
	mux.HandleFunc("GET /api/mission/meteo", guard(func(w http.ResponseWriter, r *http.Request) {
		m, n := r.FormValue("map"), r.FormValue("field")
		i := slices.IndexFunc(geo.Fields, func(f *geo.Airfield) bool { return f.Map == m && f.Name == n })
		if i < 0 {
			js(w, map[string]string{"error": "Aérodrome inconnu."})
			return
		}
		x, err := mission.FetchWx(r.Context(), geo.Fields[i])
		if err != nil {
			js(w, map[string]string{"error": "Météo réelle indisponible : " + err.Error() + ". Tes réglages n'ont pas changé."})
			return
		}
		js(w, x)
	}))
	mux.HandleFunc("POST /api/mission", guard(func(w http.ResponseWriter, r *http.Request) {
		var q mission.Ask
		if r.Header.Get("Content-Type") != "application/json" || json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&q) != nil {
			http.Error(w, "refusé", 415)
			return
		}
		v, err := a.Campaigns.CreateMission(q)
		if err != nil {
			v = map[string]any{"error": err.Error()}
		}
		js(w, v)
	}))
	mux.HandleFunc("GET /api/mission/fichier", guard(func(w http.ResponseWriter, r *http.Request) {
		f := core.Locked(a.State, func() mission.Made { return a.Campaigns.Miz })
		if f.B == nil {
			http.Error(w, "aucune mission", 404)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": f.Name}))
		w.Write(f.B)
	}))
	mux.HandleFunc("GET /plan", guard(func(w http.ResponseWriter, r *http.Request) {
		a.InUI(w, a.Plans.PlanPage(true), "", false)
	}))
	mux.HandleFunc("GET /api/plan/formulaire", guard(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Disposition", `attachment; filename="Ogma-flight-plan.html"`)
		a.InUI(w, a.Plans.PlanPage(false), "", true)
	}))
	mux.HandleFunc("GET /api/plan", guard(func(w http.ResponseWriter, r *http.Request) { js(w, a.Plans.PlanView()) }))
	mux.HandleFunc("POST /api/plan", guard(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "refusé", 415)
			return
		}
		b, _ := io.ReadAll(io.LimitReader(r.Body, 1<<19))
		var t string
		var err error
		a.Under(func() { t, err = a.Plans.PlanCmd(string(b)) })
		if err != nil {
			js(w, map[string]string{"error": err.Error()})
			return
		}
		js(w, map[string]string{"ok": t})
	}))
	mux.HandleFunc("GET /campagne", page(assets.Campaign))
	mux.HandleFunc("GET /api/campagne", guard(func(w http.ResponseWriter, r *http.Request) {
		var b []byte
		a.Under(func() { b, _ = json.Marshal(a.Campaigns.CampView()) })
		w.Header().Set("Content-Type", "application/json")
		w.Write(b)
	}))
	mux.HandleFunc("POST /api/campagne", guard(func(w http.ResponseWriter, r *http.Request) {
		var c struct{ Do, Arg string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&c) != nil {
			http.Error(w, "refusé", 400)
			return
		}
		v, err := a.Campaigns.CampDo(c.Do, c.Arg)
		if err != nil {
			js(w, map[string]string{"error": err.Error()})
			return
		}
		if v == nil {
			v = map[string]any{}
		}
		js(w, v)
	}))
	mux.HandleFunc("GET /escadrille", page(assets.Squad))
	mux.HandleFunc("GET /api/escadrille", guard(func(w http.ResponseWriter, r *http.Request) {
		js(w, core.Locked(a.State, func() any { return a.Squads.SquadView(time.Now()) }))
	}))
	mux.HandleFunc("POST /api/escadrille", guard(func(w http.ResponseWriter, r *http.Request) {
		var c struct{ Do, Arg string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&c) != nil {
			http.Error(w, "refusé", 400)
			return
		}
		err := core.Locked(a.State, func() error { return a.Squads.SquadDo(c.Do, c.Arg, time.Now()) })
		if err != nil {
			js(w, map[string]string{"error": err.Error()})
			return
		}
		js(w, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("GET /partage", page(assets.Share))
	mux.HandleFunc("GET /api/partage", guard(func(w http.ResponseWriter, r *http.Request) { js(w, map[string]any{"parts": a.shareAll().parts()}) }))
	picked := func(r *http.Request) map[string]bool {
		m := map[string]bool{}
		for _, k := range strings.Split(r.URL.Query().Get("parts"), ",") {
			m[k] = true
		}
		return m
	}
	mux.HandleFunc("GET /api/partage/fichier", guard(func(w http.ResponseWriter, r *http.Request) {
		b, _ := json.MarshalIndent(a.shareAll().keep(picked(r)), "", " ")
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Disposition", `attachment; filename="Ogma-settings.json"`)
		w.Write(b)
	}))
	mux.HandleFunc("POST /api/partage", guard(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "refusé", 415)
			return
		}
		b, _ := io.ReadAll(io.LimitReader(r.Body, shareMax+1))
		s, err := readShare(b)
		if err == nil && r.URL.Query().Has("parts") {
			var notes []string
			if notes, err = a.shareApply(s.keep(picked(r))); err == nil {
				js(w, map[string]any{"ok": true, "notes": notes})
				return
			}
		}
		if err != nil {
			js(w, map[string]string{"error": err.Error()})
			return
		}
		js(w, map[string]any{"version": s.Version, "parts": s.parts()})
	}))
	mux.HandleFunc("GET /api/controle", guard(func(w http.ResponseWriter, r *http.Request) {
		js(w, a.Control.ControlView(core.Locked(a.State, a.Phone.PhoneURL)))
	}))
	mux.HandleFunc("GET /api/bilan", guard(func(w http.ResponseWriter, r *http.Request) { js(w, a.Reviews.Report(r.URL.Query().Get("id"))) }))
	mux.HandleFunc("GET /api/rejeu", guard(func(w http.ResponseWriter, r *http.Request) { js(w, a.Recorder.Replay(r.URL.Query().Get("id"))) }))
	mux.HandleFunc("GET /api/vols", guard(func(w http.ResponseWriter, r *http.Request) { js(w, a.Reviews.Flights(r.URL.Query().Get("id"))) }))
	mux.HandleFunc("GET /api/defauts", guard(func(w http.ResponseWriter, r *http.Request) {
		l := core.Locked(a.State, func() []logs.Defect { return slices.Clone(a.Defects.List) })
		slices.Reverse(l)
		if l == nil {
			l = []logs.Defect{}
		}
		js(w, l)
	}))
	mux.HandleFunc("GET /api/appris", guard(func(w http.ResponseWriter, r *http.Request) { js(w, a.Lessons.LessonsView()) }))
	mux.HandleFunc("GET /api/rejoue", guard(func(w http.ResponseWriter, r *http.Request) { js(w, a.Recorder.RerunView(r.URL.Query().Get("id"))) }))
	mux.HandleFunc("GET /api/rapport", guard(func(w http.ResponseWriter, r *http.Request) {
		b, name, err := a.Reports.ReportFile()
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
		w.Write(b)
	}))
	mux.HandleFunc("GET /api/rapport/texte", guard(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		io.WriteString(w, a.Reports.ReportText())
	}))
	mux.HandleFunc("GET /api/tir", guard(func(w http.ResponseWriter, r *http.Request) {
		js(w, core.Locked(a.State, func() any { return a.Scores.Book.View() }))
	}))
	mux.HandleFunc("GET /api/carnet", guard(func(w http.ResponseWriter, r *http.Request) {
		js(w, core.Locked(a.State, func() any { return a.Logbooks.Lb.View(time.Now()) }))
	}))
	mux.HandleFunc("GET /api/qr", guard(func(w http.ResponseWriter, r *http.Request) {
		u := core.Locked(a.State, a.Phone.PhoneURL)
		w.Header().Set("Content-Type", "image/png")
		w.Write(web.QrPNG(u))
	}))
	mux.HandleFunc("GET /licences", guard(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write(assets.Licenses)
	}))
	mux.HandleFunc("GET /api/state", guard(func(w http.ResponseWriter, r *http.Request) {
		n := 0
		fmt.Sscan(r.URL.Query().Get("since"), &n)
		js(w, a.state(n))
	}))
	mux.HandleFunc("GET /api/nouveautes", guard(func(w http.ResponseWriter, r *http.Request) {
		js(w, core.Locked(a.State, a.News))
	}))
	mux.HandleFunc("GET /api/planches", guard(func(w http.ResponseWriter, r *http.Request) { js(w, dcs.BoardsView()) }))
	mux.HandleFunc("GET /api/terrain", guard(func(w http.ResponseWriter, r *http.Request) { js(w, a.lookField(r.URL.Query().Get("f"))) }))
	mux.HandleFunc("GET /api/setup", guard(func(w http.ResponseWriter, r *http.Request) { js(w, a.setup()) }))
	mux.HandleFunc("POST /api/cmd", guard(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "refusé", 415)
			return
		}
		b, err := io.ReadAll(io.LimitReader(r.Body, 1<<16))
		if err == nil {
			err = a.command(b)
		}
		if err != nil {
			js(w, map[string]string{"error": err.Error()})
			return
		}
		js(w, map[string]bool{"ok": true})
	}))
	http.Serve(l, mux)
}

// Main runs Ogma; news is the changelog shown in the window after an update.
func Main(version, news string) {
	online.Version, core.Changelog = version, news
	noWin := flag.Bool("sans-fenetre", false, "do not open the window")
	dir := flag.String("donnees", desktop.DataDir(), "data folder")
	after := flag.Bool("apres-maj", false, "restart after an update")
	quiet := flag.Bool("avec-dcs", false, "started by DCS: no window")
	redo := flag.Bool("rejouer", false, "replay the recorded flights with this version, then exit")
	flag.Parse()
	if *redo {
		log.SetOutput(io.Discard)
		logs.RerunAll(*dir, "")
		return
	}
	url := "http://" + core.UiAddr + "/"
	l, err := net.Listen("tcp4", core.UiAddr)
	for i := 0; err != nil && *after && i < 40; i++ { // the old version is closing
		time.Sleep(250 * time.Millisecond)
		l, err = net.Listen("tcp4", core.UiAddr)
	}
	if err != nil && *quiet {
		return
	}
	if err != nil {
		// Ogma is probably already running: ask it to show its window.
		c := http.Client{Timeout: 3 * time.Second}
		if r, e := c.Post(url+"api/cmd", "application/json", strings.NewReader(`{"cmd":"show"}`)); e == nil && r.StatusCode == 200 {
			return
		}
		desktop.FatalBox("Le port local 47810 est déjà utilisé par un autre programme.")
		return
	}
	// Update dropped in while Ogma was closed.
	if !*after && desktop.UpdateReady() {
		l.Close()
		if desktop.ApplyUpdate() == nil {
			return
		}
		if l, err = net.Listen("tcp4", core.UiAddr); err != nil {
			return
		}
	}
	go desktop.CleanUpdate()
	if err := os.MkdirAll(*dir, 0o755); err != nil {
		desktop.FatalBox("Dossier de données inaccessible : " + err.Error())
		return
	}
	if f, err := logs.OpenLog(*dir); err == nil {
		log.SetOutput(logs.LineLog{Writer: f})
	}
	log.Print("Ogma ", online.Version)
	a := newApp(*dir)
	if _, err := dcs.ListenExport(a.Link.OnExport); err != nil {
		log.Print("UDP: ", err)
		a.Add("info", "Liaison avec DCS impossible : le port local 47811 n'est pas disponible. Ferme le programme qui l'utilise, puis relance Ogma.", "")
	}
	dcs.RefreshHooks(a.Cfg.WithDCS)
	go a.ticks()
	go a.Link.WatchDCS()
	go a.Recorder.WatchReruns()
	go a.Voices.SpeakLoop()
	go a.Recorded.AtisLoop()
	go a.Chat.Ambiance()
	go desktop.RunJoysticks()
	go a.WatchSRS()
	go a.Finder.FollowSRS()
	go a.Updates.WatchOnline()
	go a.Lessons.WatchCommon()
	go a.Finder.WatchSRSState()
	go a.Voices.PttLoop()
	go func() { a.Voices.OpenMic(); a.Voices.Voices(false) }()
	a.Mu.Lock()
	a.Sharing.SetShared()
	a.Phone.SetPhone()
	a.Link.StartTacview()
	a.Mu.Unlock()
	go a.serve(l)
	if !*noWin && !*quiet {
		go showUI(*dir)
	}
	// Closing the window does not stop Ogma: it stays next to the clock.
	if err := runTray(a); err != nil {
		log.Print("icon: ", err)
	}
	select {}
}
