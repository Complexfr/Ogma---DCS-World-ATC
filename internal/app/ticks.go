package app

import (
	"time"

	"ogma/internal/app/radio"
	"ogma/internal/config"
	"ogma/internal/domain/atc/model"
)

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
	if h.Say != "" && !a.hintAt.IsZero() && now.Sub(a.hintAt) > config.Coach.HintAfter && a.RxSvc == "" && len(a.Speech) == 0 && !a.Talking {
		a.hintAt = time.Time{}
		a.Subtitle("", a.SubTr("À dire : "+h.Say), 'g', config.Subtitles.Hint)
	}
}

// ticks keeps the program running, four times a second.
func (a *App) ticks() {
	last, sec := time.Now(), time.Time{}
	for now := range a.Life.Every(config.Window.Tick) {
		a.Under(func() {
			dt := min(now.Sub(last).Seconds(), 1)
			last = now
			a.moveWorld(dt, now)
			if now.Sub(sec) >= time.Second {
				sec = now
				a.everySecond(now)
			}
			a.Reviews.WatchFlight()
			a.watchLinks(now)
		})
	}
}

// moveWorld moves the simulator, or says whether the other aircraft are seen (lock held).
func (a *App) moveWorld(dt float64, now time.Time) {
	if a.Cfg.Source == "sim" {
		if a.Sim.F != a.E.F {
			a.Sim.Move(a.E.F)
		}
		a.Sim.Step(dt, a.E.Pilots["own"])
		a.Sim.Feed(a.E, now)
	} else {
		a.E.Tr.SeesOthers = a.WorldOK && now.Sub(a.LastWorld) < config.Dcs.Live || now.Sub(a.LastTac) < config.Dcs.Live || a.Sharing.Sh != nil && a.Sharing.Sh.Shared > 0
	}
}

// everySecond runs the engine and each part of the program (lock held).
func (a *App) everySecond(now time.Time) {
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

// watchLinks notices that DCS or Tacview no longer sends anything (lock held).
func (a *App) watchLinks(now time.Time) {
	if a.DcsLive && now.Sub(a.Link.LastDCS) > config.Dcs.Live {
		a.DcsLive = false
		if a.Paused = a.DcsRunning && a.Cfg.Source == "dcs"; !a.Paused {
			a.Add("info", "DCS déconnecté. Ogma se reconnectera tout seul.", "")
		}
	}
	if a.TacLive && now.Sub(a.Link.LastTacSeen) > config.Dcs.Live {
		a.TacLive = false
		if !a.DcsLive {
			a.Add("info", "DCS déconnecté. Ogma se reconnectera tout seul.", "")
		}
	}
}
