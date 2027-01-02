package app

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/adapter/desktop"
	"ogma/internal/adapter/voice"
	"ogma/internal/app/core"
	"ogma/internal/config"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/atc/tactical"
	"ogma/internal/domain/sim"
)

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
	a.Aid.Connect()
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

// request is a command of the window: its name, a word, and the settings or codes sent with it.
type request struct {
	Cmd, Arg string
	Config   json.RawMessage
}

// handler runs one command.
type handler func(a *App, c request) error

// locked holds the lock while the command runs.
func locked(h handler) handler {
	return func(a *App, c request) error {
		a.Mu.Lock()
		defer a.Mu.Unlock()
		return h(a, c)
	}
}

// always runs a command that cannot fail.
func always(f func(a *App, c request)) handler {
	return func(a *App, c request) error {
		f(a, c)
		return nil
	}
}

// commands are the orders of the window, by name.
var commands = map[string]handler{
	// Radio and flight.
	"say":          always((*App).say),
	"defaut":       locked((*App).noteDefect),
	"controle":     locked(func(a *App, c request) error { return a.Control.ControlCmd(c.Arg) }),
	"check":        locked(always(func(a *App, c request) { a.Crew.CheckCmd(c.Arg) })),
	"mission-stop": locked(always(func(a *App, c request) { a.E.Tasks.Mission = nil })),
	"sous-titre":   locked((*App).showSubtitle),
	"atis":         locked((*App).toggleAtis),
	"piste":        locked(always(func(a *App, c request) { a.E.ToggleRwy() })),
	"raid":         locked(func(a *App, c request) error { return a.Raid.RaidCmd(c.Arg) }),
	"exercice":     locked(func(a *App, c request) error { return a.Exercises.StartExercise(c.Arg) }),

	// Simulator and session.
	"reset":    locked(always(func(a *App, c request) { a.Settings.Reset() })),
	"place":    locked(always((*App).place)),
	"scenario": locked(always(func(a *App, c request) { a.Sim.Scenario(c.Arg) })),

	// Settings.
	"vu":         locked(always(func(a *App, c request) { a.MarkSeen() })),
	"config":     (*App).changeConfig,
	"srs-suivre": locked(always(func(a *App, c request) { a.Finder.JoinSRS() })),
	"capture":    locked(always((*App).captureButton)),
	"unbind":     locked(always((*App).unbind)),
	"aid-key":    locked(func(a *App, c request) error { return a.Aid.SetKey(c.Arg) }),
	"installall": (*App).installAll,
	"install":    (*App).install,
	"uninstall":  (*App).uninstall,

	// Voices, and tuning to the player's voice.
	"download":        always(func(a *App, c request) { go a.Voices.Voices(true) }),
	"ecouter":         func(a *App, c request) error { return a.Voices.Listen(c.Arg) },
	"calibrer":        (*App).readAloud,
	"calibrer-regler": func(a *App, c request) error { return a.Calibration.TuneVoice() },
	"calibrer-normal": always((*App).untune),
	"calibrer-zero":   locked(func(a *App, c request) error { return a.Calibration.CalibClear() }),

	// Codes and kneeboard.
	"codes":          (*App).setCodes,
	"codes-nouveaux": locked(func(a *App, c request) error { return a.Codes.SetAuth(tactical.NewAuth(a.Cfg.Auth)) }),
	"codes-planche":  func(a *App, c request) error { return a.Codes.WriteAuthBoard() },
	"kneeboard":      func(a *App, c request) error { return a.Boards.WriteBoards(c.Arg) },
	"kneeboard-zero": func(a *App, c request) error { return a.Boards.ClearBoards(c.Arg == "codes") },

	// What Ogma keeps.
	"appris-oublie": always(func(a *App, c request) { a.Lessons.ForgetLesson(c.Arg) }),
	"appris-envoye": always(func(a *App, c request) { a.Lessons.LessonsSent(c.Arg == "non") }),
	"defauts-zero":  locked(func(a *App, c request) error { return a.Defects.ClearDefects() }),
	"vols-zero":     locked(func(a *App, c request) error { return a.Reviews.ClearFlights() }),
	"carnet-zero":   locked(always((*App).clearLogbook)),

	// The program.
	"chercher-maj":  func(a *App, c request) error { return a.Updates.LookOnline() },
	"mettre-a-jour": func(a *App, c request) error { return a.Updates.Upgrade() },
	"show":          always(func(a *App, c request) { go showUI(a.Dir) }),
	"radios":        always(func(a *App, c request) { go showRadios(a.Dir) }),
	"quit":          always(func(a *App, c request) { go func() { time.Sleep(config.Window.QuitWait); core.Exit() }() }),
}

// command runs an order of the window.
func (a *App) command(body []byte) error {
	var c request
	if err := json.Unmarshal(body, &c); err != nil {
		return err
	}
	run, ok := commands[c.Cmd]
	if !ok {
		return fmt.Errorf("commande inconnue")
	}
	return run(a, c)
}

// say passes a typed message to ATC.
func (a *App) say(c request) {
	if t := strings.TrimSpace(c.Arg); t != "" {
		a.Voices.Hear(strings.ToValidUTF8(t[:min(len(t), 400)], ""), "écrit")
	}
}

// noteDefect keeps a reported defect (lock held).
func (a *App) noteDefect(c request) error {
	if err := a.Defects.NoteDefect(c.Arg, false); err != nil {
		return err
	}
	a.LogLine("info", "Défaut noté.", "")
	return nil
}

// changeConfig applies the settings, then opens the microphone or loads the voices again.
func (a *App) changeConfig(c request) error {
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
	return nil
}

// place puts the simulated aircraft somewhere, in a new session (lock held).
func (a *App) place(c request) {
	a.Settings.Reset()
	if a.Sim.F != a.E.F {
		a.Sim.Move(a.E.F)
	}
	npc := a.Sim.NPC
	a.Sim.Place(c.Arg)
	a.Sim.NPC = npc
}

// captureButton waits for the key or the joystick button to talk with (lock held).
func (a *App) captureButton(c request) {
	if a.Voices.Capture != "" || c.Arg != "key" && c.Arg != "joy" {
		return
	}
	a.Voices.Capture = c.Arg
	a.Life.Go(func() { a.captured(c.Arg) })
}

// captured keeps the button pressed within ten seconds; kind is "key" or "joy".
func (a *App) captured(kind string) {
	a.Life.Pause(config.Window.KeyWait)
	end := time.Now().Add(config.Window.KeyMax)
	p, ok := a.Voices.Scan(kind, func() bool { return time.Now().Before(end) && !a.Life.Over() })
	for ok && a.Voices.Pressed(p) && a.Life.Pause(config.Window.KeyPoll) {
	}
	a.Mu.Lock()
	defer a.Mu.Unlock()
	a.Voices.Capture = ""
	if a.Life.Over() { // the settings no longer change
		return
	}
	if !ok {
		if kind == "joy" {
			a.Add("info", "Aucun bouton de joystick détecté.", "")
		}
		return
	}
	a.bind(kind, p)
}

// unbind forgets the key or the joystick button to talk with (lock held).
func (a *App) unbind(c request) { a.bind(c.Arg, desktop.PTT{}) }

// bind changes the joystick button if kind is "joy", else the key (lock held).
func (a *App) bind(kind string, p desktop.PTT) {
	if kind == "joy" {
		a.Cfg.JoyPTT = p
	} else {
		a.Cfg.PTT = p
	}
	a.Settings.Apply()
	a.Save()
}

// installAll installs the link in every DCS profile.
func (a *App) installAll(request) error {
	l := dcs.DcsProfiles()
	if len(l) == 0 {
		return fmt.Errorf("aucun profil DCS trouvé dans Parties enregistrées")
	}
	for _, d := range l {
		if err := dcs.InstallHook(d); err != nil {
			return err
		}
	}
	return a.startWithDCS()
}

// install installs the link in one DCS profile.
func (a *App) install(c request) error {
	if !slices.Contains(dcs.DcsProfiles(), c.Arg) {
		return fmt.Errorf("profil DCS introuvable")
	}
	if err := dcs.InstallHook(c.Arg); err != nil {
		return err
	}
	return a.startWithDCS()
}

// uninstall removes the link from one DCS profile.
func (a *App) uninstall(c request) error {
	if !slices.Contains(dcs.DcsProfiles(), c.Arg) {
		return fmt.Errorf("profil DCS introuvable")
	}
	return dcs.UninstallHook(c.Arg)
}

// startWithDCS writes the "Start Ogma with DCS" setting in the profiles (takes the lock).
func (a *App) startWithDCS() error {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	return a.Panel.SetWithDCS()
}

// readAloud records a calibration phrase, or stops.
func (a *App) readAloud(c request) error {
	n := -1
	fmt.Sscan(c.Arg, &n)
	return a.Calibration.CalibTalk(n)
}

// untune goes back to the recognition without tuning.
func (a *App) untune(request) {
	a.Under(func() {
		a.Cfg.Tune, a.Calibration.TuneText = voice.Tune{}, "Réglage normal repris."
		a.Save()
	})
	go a.Voices.Voices(false)
}

// showSubtitle shows an example in the game (lock held).
func (a *App) showSubtitle(request) error {
	if !a.OverlayLive() {
		return fmt.Errorf("les sous-titres ne sont pas actifs dans DCS")
	}
	a.Subtitle(a.E.F.Name+" Tower", "Colt 1-1, wind calm, runway 13, cleared for take-off.", 'a', config.Subtitles.Short)
	return nil
}

// toggleAtis starts or stops the ATIS (lock held).
func (a *App) toggleAtis(request) error {
	if a.Syn == nil {
		return fmt.Errorf("les voix ne sont pas encore téléchargées")
	}
	a.Recorded.AtisAsk, a.Recorded.AtisSaid = !a.Recorded.AtisAsk, ""
	return nil
}

// setCodes changes the military codes.
func (a *App) setCodes(c request) error {
	var n model.Auth
	if err := json.Unmarshal(c.Config, &n); err != nil {
		return err
	}
	a.Mu.Lock()
	defer a.Mu.Unlock()
	return a.Codes.SetAuth(n)
}

// clearLogbook erases the logbook (lock held).
func (a *App) clearLogbook(request) {
	a.Logbooks.Lb.L = nil
	a.Logbooks.Lb.Save()
}
