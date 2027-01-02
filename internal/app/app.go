package app

import (
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/adapter/desktop"
	"ogma/internal/adapter/srs"
	"ogma/internal/adapter/store"
	"ogma/internal/app/cockpit"
	"ogma/internal/app/core"
	"ogma/internal/app/link"
	"ogma/internal/app/logs"
	"ogma/internal/app/multi"
	"ogma/internal/app/party"
	"ogma/internal/app/play"
	"ogma/internal/app/radio"
	"ogma/internal/app/reports"
	"ogma/internal/app/update"
	"ogma/internal/app/voices"
	"ogma/internal/app/web"
	"ogma/internal/config"
	"ogma/internal/domain/analysis"
	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/atc/tactical"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/sim"
)

// App is the whole program: its parts, and the answers to the window.
type App struct {
	*core.Base
	Session     *logs.Session
	Logbooks    *logs.Logbooks
	Reviews     *logs.Reviews
	Recorder    *logs.Recorder
	Defects     *logs.Defects
	Boards      *cockpit.Boards
	Areas       *cockpit.Areas
	Sky         *cockpit.Sky
	Rights      *cockpit.Rights
	Airspaces   *cockpit.Airspaces
	Channels    *cockpit.Channels
	Field       *cockpit.Field
	Wingmates   *cockpit.Wingmates
	Plans       *party.Plans
	Squads      *party.Squads
	Sharing     *multi.Sharing
	Finder      *radio.Finder
	Scores      *radio.Scores
	Recorded    *radio.Recorded
	Radio       *radio.Radio
	Control     *radio.Control
	Chat        *radio.Chat
	Crew        *radio.Crew
	Aid         *radio.Aid
	Coach       *radio.Coach
	Updates     *update.Updates
	Voices      *voices.Voices
	Bridge      *voices.Bridge
	Calibration *voices.Calibration
	Settings    *play.Settings
	Codes       *play.Codes
	Raid        *play.Raid
	Exercises   *play.Exercises
	Campaigns   *play.Campaigns
	Reports     *reports.Reports
	Lessons     *reports.Lessons
	Panel       *web.Panel
	Phone       *web.Phone
	Link        *link.Link
	hint        model.Hint
	hintAt      time.Time

	joysticks func()                 // follows the joysticks of the PC, for as long as the program runs
	export    io.Closer              // messages from DCS
	window    *http.Server           // pages of the window
	door      net.Listener           // where the window connects: while it is open, no other Ogma starts
	farewell  atomic.Pointer[func()] // what the icon does before Ogma closes, nil without an icon
	leaving   sync.Once
	closing   sync.Once
}

// wire gives each part the others it needs, from the lowest to the highest.
func wire(s *core.State) *App {
	d := core.NewBase(s)
	e := &App{Base: d, joysticks: desktop.RunJoysticks}
	e.Session = &logs.Session{Base: d}
	e.Logbooks = &logs.Logbooks{Base: d, Session: e.Session}
	e.Reviews = &logs.Reviews{Base: d, Session: e.Session, Logbooks: e.Logbooks}
	e.Recorder = &logs.Recorder{Base: d, Session: e.Session}
	e.Defects = &logs.Defects{Base: d, Session: e.Session, Recorder: e.Recorder}
	e.Boards = &cockpit.Boards{Base: d}
	e.Areas = &cockpit.Areas{Base: d}
	e.Sky = &cockpit.Sky{Base: d}
	e.Rights = &cockpit.Rights{Base: d}
	e.Airspaces = &cockpit.Airspaces{Base: d}
	e.Channels = &cockpit.Channels{Base: d}
	e.Field = &cockpit.Field{Base: d}
	e.Wingmates = &cockpit.Wingmates{Base: d, Session: e.Session}
	e.Plans = &party.Plans{Base: d}
	e.Squads = &party.Squads{Base: d, Logbooks: e.Logbooks}
	e.Sharing = &multi.Sharing{Base: d, Reviews: e.Reviews, Field: e.Field, Wingmates: e.Wingmates, Plans: e.Plans, Squads: e.Squads}
	e.Finder = &radio.Finder{Base: d, Sharing: e.Sharing}
	e.Scores = &radio.Scores{Base: d, Session: e.Session, Sharing: e.Sharing}
	e.Recorded = &radio.Recorded{Base: d}
	e.Radio = &radio.Radio{Base: d, Reviews: e.Reviews, Recorder: e.Recorder, Field: e.Field, Sharing: e.Sharing, Recorded: e.Recorded}
	e.Control = &radio.Control{Base: d, Plans: e.Plans, Sharing: e.Sharing, Radio: e.Radio}
	e.Chat = &radio.Chat{Base: d, Sharing: e.Sharing}
	e.Crew = &radio.Crew{Base: d, Wingmates: e.Wingmates, Radio: e.Radio}
	e.Aid = &radio.Aid{Base: d, Recorder: e.Recorder, Crew: e.Crew, Make: radio.MakeInterpreter}
	e.Coach = &radio.Coach{Base: d, Session: e.Session, Reviews: e.Reviews, Scores: e.Scores}
	e.Updates = &update.Updates{Base: d}
	e.Voices = &voices.Voices{Base: d, Open: voices.OpenPC, Pressed: desktop.Pressed, Keys: func() (int, bool) { return core.Locked(d.State, d.SrsProfile).Keyed(srs.Down) }, Scan: voices.ScanPC, Reviews: e.Reviews, Defects: e.Defects, Field: e.Field, Sharing: e.Sharing, Radio: e.Radio, Crew: e.Crew}
	e.Bridge = &voices.Bridge{Base: d, Voices: e.Voices}
	e.Calibration = &voices.Calibration{Base: d, Voices: e.Voices}
	e.Settings = &play.Settings{Base: d, Session: e.Session, Reviews: e.Reviews, Boards: e.Boards, Areas: e.Areas, Channels: e.Channels, Field: e.Field, Plans: e.Plans, Scores: e.Scores, Control: e.Control}
	e.Codes = &play.Codes{Base: d, Settings: e.Settings}
	e.Raid = &play.Raid{Base: d}
	e.Exercises = &play.Exercises{Base: d, Session: e.Session, Settings: e.Settings}
	e.Campaigns = &play.Campaigns{Base: d}
	e.Reports = &reports.Reports{Base: d, Session: e.Session, Defects: e.Defects, Rights: e.Rights, Sharing: e.Sharing, Voices: e.Voices, Aid: e.Aid}
	e.Lessons = &reports.Lessons{Base: d, Crew: e.Crew, Reports: e.Reports}
	e.Panel = &web.Panel{Base: d, Rights: e.Rights, Defects: e.Defects, Field: e.Field, Voices: e.Voices}
	e.Phone = &web.Phone{Base: d, Control: e.Control}
	e.Link = &link.Link{Base: d, Boards: e.Boards, Areas: e.Areas, Sky: e.Sky, Channels: e.Channels, Field: e.Field, Wingmates: e.Wingmates, Sharing: e.Sharing, Scores: e.Scores, Radio: e.Radio, Voices: e.Voices, Settings: e.Settings, Panel: e.Panel}
	return e
}

// emptyApp connects the parts, without any data.
func emptyApp() *App {
	a := wire(&core.State{})
	a.Friends, a.Rights.Located = a.Sharing.Linked, a.Sharing.Located
	a.Mode, a.Reapply, a.Phone.Obey, a.Phone.Describe = a.Sharing.Sharing, a.Settings.Apply, a.command, func(since int) web.Shown {
		return core.Locked(a.State, func() web.Shown { return a.shown(since) })
	}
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
		for _, x := range nlu.UseLocal(string(b)) {
			log.Print("procedures.txt: ", x)
		}
	}
	a := emptyApp()
	a.Dir, a.E, a.Sim = dir, atc.Open(geo.Batumi, a.ports()), sim.New(geo.Batumi)
	a.SrsPort, a.Finder.Kick, a.TxRadio = config.Ports.SrsState, make(chan struct{}, 1), -1
	a.Speech, a.VoiceOK, a.Link.TacStatus = make(chan core.Speech, 20), "absente", "désactivé"
	a.Scores.Book = tactical.LoadBook(store.DataFile(dir, "range.json"))
	a.Logbooks.Lb = analysis.LoadLogbook(store.DataFile(dir, "logbook.json"))
	a.Squads.Mine = party.LoadSquad(dir)
	a.Campaigns.Current = play.LoadCampaign(dir)
	a.Panel.Window = dcs.LoadPanel(dir)
	a.E.Book = a.Scores.Book
	a.Airspaces.Load()
	a.Defects.List = logs.ReadDefects(a.Defects.DefectFile())
	a.Plans.LoadPlans()
	a.LoadSeen()
	a.Settings.Load()
	a.Lessons.StartLessons() // follows the settings
	a.Aid.Load()
	a.Calibration.LoadCalib()
	a.Sim = sim.New(a.E.F)
	a.Field.Shown = a.E.F
	return a
}

// ports connects the engine to the program: what it says, and what it reports.
func (a *App) ports() desk.Ports {
	to := desk.Ports{Teach: a.Lessons.TaughtBy, Doubt: a.Aid.Ask}
	to.Light = func(color, mean string) {
		text := "Signal de la tour : " + color + ", " + mean + "."
		a.Add("info", text, "")
		a.Subtitle(a.SubTr("Tour"), a.SubTr("Signal")+" "+a.SubTr(color)+" : "+a.SubTr(mean), 'a', config.Subtitles.Light)
	}
	to.Out = func(p *model.Pilot, text string) {
		if a.Standby() {
			return // another Ogma controls
		}
		if a.Control.Propose(nil, a.E, p, text) {
			return // a person holds this position
		}
		a.Radio.Emit(p, text)
	}
	to.Lost = func(p *model.Pilot) {
		if now := time.Now(); now.Sub(a.Missed) > config.Talk.MissedEvery {
			a.Missed = now
			a.Add("info", a.E.Station(p, p.Svc)+" t'a répondu, mais tu es "+desk.TooFar+".", "")
		}
	}
	to.Grade = func(p *model.Pilot, g model.Grade) {
		if a.Crew.Duty.Quiet {
			return // copilot phrase
		}
		a.Reviews.Graded(g)
		if r := a.Exercises.Run; r != nil && !r.Over {
			r.N, r.Sum = r.N+1, r.Sum+g.Score
		}
	}
	to.Miss = func(p *model.Pilot, heard, norm string) {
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
	return to
}
