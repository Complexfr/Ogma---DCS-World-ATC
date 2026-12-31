package app

import (
	"time"

	"ogma/internal/app/cockpit"
	"ogma/internal/app/core"
	"ogma/internal/app/link"
	"ogma/internal/app/logs"
	"ogma/internal/app/multi"
	"ogma/internal/app/update"
	"ogma/internal/app/party"
	"ogma/internal/app/play"
	"ogma/internal/app/radio"
	"ogma/internal/app/reports"
	"ogma/internal/app/voices"
	"ogma/internal/app/web"
	"ogma/internal/domain/atc/model"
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
	Coach       *radio.Coach
	Updates     *update.Updates
	Voices      *voices.Voices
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
}

// wire gives each part the others it needs, from the lowest to the highest.
func wire(s *core.State) *App {
	d := core.NewBase(s)
	e := &App{Base: d}
	e.Session = &logs.Session{Base: d}
	e.Logbooks = &logs.Logbooks{Base: d, Session: e.Session}
	e.Reviews = &logs.Reviews{Base: d, Session: e.Session, Logbooks: e.Logbooks}
	e.Recorder = &logs.Recorder{Base: d, Session: e.Session}
	e.Defects = &logs.Defects{Base: d, Session: e.Session, Recorder: e.Recorder}
	e.Boards = &cockpit.Boards{Base: d}
	e.Areas = &cockpit.Areas{Base: d}
	e.Sky = &cockpit.Sky{Base: d}
	e.Rights = &cockpit.Rights{Base: d}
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
	e.Coach = &radio.Coach{Base: d, Session: e.Session, Reviews: e.Reviews, Scores: e.Scores}
	e.Updates = &update.Updates{Base: d}
	e.Voices = &voices.Voices{Base: d, Reviews: e.Reviews, Defects: e.Defects, Field: e.Field, Sharing: e.Sharing, Radio: e.Radio, Crew: e.Crew}
	e.Calibration = &voices.Calibration{Base: d, Voices: e.Voices}
	e.Settings = &play.Settings{Base: d, Session: e.Session, Reviews: e.Reviews, Boards: e.Boards, Areas: e.Areas, Channels: e.Channels, Field: e.Field, Plans: e.Plans, Scores: e.Scores, Control: e.Control}
	e.Codes = &play.Codes{Base: d, Settings: e.Settings}
	e.Raid = &play.Raid{Base: d}
	e.Exercises = &play.Exercises{Base: d, Session: e.Session, Settings: e.Settings}
	e.Campaigns = &play.Campaigns{Base: d}
	e.Reports = &reports.Reports{Base: d, Session: e.Session, Defects: e.Defects, Rights: e.Rights, Sharing: e.Sharing, Voices: e.Voices}
	e.Lessons = &reports.Lessons{Base: d, Crew: e.Crew, Reports: e.Reports}
	e.Panel = &web.Panel{Base: d, Defects: e.Defects, Field: e.Field, Voices: e.Voices}
	e.Phone = &web.Phone{Base: d, Control: e.Control}
	e.Link = &link.Link{Base: d, Boards: e.Boards, Areas: e.Areas, Sky: e.Sky, Channels: e.Channels, Field: e.Field, Wingmates: e.Wingmates, Sharing: e.Sharing, Scores: e.Scores, Radio: e.Radio, Voices: e.Voices, Settings: e.Settings, Panel: e.Panel}
	return e
}
