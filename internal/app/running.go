package app

import (
	"context"
	"log"
	"net"
	"net/http"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/config"
)

// start opens the links with the outside and runs everything that works in the
// background; l is where the window connects.
func (a *App) start(l net.Listener) {
	if c, err := dcs.ListenExport(a.Link.OnExport); err != nil {
		log.Print("UDP: ", err)
		a.Add("info", "Liaison avec DCS impossible : le port local 47811 n'est pas disponible. Ferme le programme qui l'utilise, puis relance Ogma.", "")
	} else {
		a.export = c
	}
	dcs.RefreshHooks(a.Cfg.WithDCS)
	for _, f := range []func(){
		a.ticks, a.Link.WatchDCS, a.Recorder.WatchReruns, a.Voices.SpeakLoop, a.Recorded.AtisLoop, a.Chat.Ambiance,
		a.WatchSRS, a.Finder.FollowSRS, a.Updates.WatchOnline, a.Lessons.WatchCommon, a.Finder.WatchSRSState, a.Voices.PttLoop,
	} {
		a.Life.Go(f)
	}
	go a.joysticks() // Windows ends it with the program: it holds nothing
	a.Life.Go(func() {
		a.Voices.OpenMic()
		go a.Voices.Voices(false) // loading the models takes too long for closing to wait
	})
	a.Under(func() {
		a.Sharing.SetShared()
		a.Phone.SetPhone()
		a.Link.StartTacview()
	})
	// Some answers are slow: a search for a new version waits for GitHub.
	a.window = &http.Server{Handler: a.routes(), ReadHeaderTimeout: config.Window.ReadHeader, ReadTimeout: config.Window.Read, WriteTimeout: config.Window.Write, IdleTimeout: config.Window.Idle, MaxHeaderBytes: 1 << 16}
	a.door = l
	a.Life.Go(func() { a.window.Serve(doorway{l}) })
}

// leave closes Ogma, whoever asks for it: the window, the icon, Windows or an update.
func (a *App) leave() {
	a.leaving.Do(func() {
		if f := a.farewell.Load(); f != nil {
			within(config.Closing.Step, *f)
		}
	})
	a.close()
}

// close stops everything in order: first what comes in, then the background work, and
// last it saves the flight. Each step has a time limit, so that a stuck Ogma can always be
// closed: what is not finished then is lost. The port of the window is freed at the very end:
// after an update, the new version waits for it before it touches the data folder and the
// microphone.
func (a *App) close() {
	a.closing.Do(func() {
		log.Print("closing")
		a.Life.Stop()
		if a.export != nil {
			a.export.Close()
		}
		within(config.Closing.Step, func() {
			a.Under(func() {
				a.Sharing.Leave()
				a.Link.StopTacview()
				a.Phone.Close()
			})
		})
		if a.window != nil {
			ctx, stop := context.WithTimeout(context.Background(), config.Closing.Step)
			defer stop()
			if a.window.Shutdown(ctx) != nil {
				a.window.Close()
			}
		}
		if !a.Life.End(config.Closing.Work) {
			log.Print("closing: a part of Ogma did not stop in time")
		}
		a.Recorder.LastSave(config.Closing.Save)
		within(config.Closing.Step, func() {
			var m interface{ Close() }
			a.Under(func() {
				if a.Mic != nil {
					m, a.Mic = a.Mic, nil
				}
			})
			if m != nil {
				m.Close()
			}
		})
		log.Print("closed")
		if a.door != nil {
			a.door.Close()
		}
	})
}

// within runs f, and gives up waiting for it after a while.
func within(limit time.Duration, f func()) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		f()
	}()
	select {
	case <-done:
	case <-time.After(limit):
	}
}
