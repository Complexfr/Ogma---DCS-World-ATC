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
