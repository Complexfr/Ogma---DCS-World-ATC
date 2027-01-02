package play

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/adapter/desktop"
	"ogma/internal/adapter/srs"
	"ogma/internal/adapter/voice"
	"ogma/internal/app/cockpit"
	"ogma/internal/app/core"
	"ogma/internal/app/logs"
	"ogma/internal/app/party"
	"ogma/internal/app/radio"
	"ogma/internal/config"
	"ogma/internal/domain/analysis"
	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/ambiance"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/atc/tactical"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
)

// Settings applies the settings.
type Settings struct {
	*core.Base
	Session  *logs.Session
	Reviews  *logs.Reviews
	Boards   *cockpit.Boards
	Areas    *cockpit.Areas
	Channels *cockpit.Channels
	Field    *cockpit.Field
	Plans    *party.Plans
	Scores   *radio.Scores
	Control  *radio.Control

	PttName, JoyName string
}

func (a *Settings) Load() {
	a.Cfg = core.Defaults()
	if b, err := os.ReadFile(filepath.Join(a.Dir, "config.json")); err == nil {
		a.Cfg.Welcomed = true // already used before the wizard existed
		a.Cfg.UI = ""         // settings without a language keep the Windows one
		json.Unmarshal(b, &a.Cfg)
	}
	a.Apply()
}

// Apply passes the settings to the engine (lock held).
func (a *Settings) Apply() {
	a.checkRadio()
	a.setField()
	a.Areas.SetAreas()
	a.E.Moods, a.E.Tasks.Missions = a.Cfg.Moods, a.Cfg.Missions
	a.E.Slips, a.E.Relief = a.Cfg.Slips, a.Cfg.Relief
	a.E.Surprises.Surprise, a.E.Surprises.Often = a.Cfg.Surprise, ambiance.SurpriseEvery(a.Cfg.Often)
	a.Cfg.Awacs = desk.AwacsWord(a.Cfg.Awacs)
	a.Boards.SetAwacs()
	a.Channels.SetBook()
	a.E.Range = a.Cfg.Range && (!a.Cfg.Shared || a.Cfg.Group) // in "Shared" mode, SRS handles the range
	a.setCodes()
	a.checkWindow()
	a.E.French = a.FrenchOn()
	phrase.UsPoint.Store(a.E.Us())
	a.setPlan()
	if a.Cfg.InHg {
		a.Cfg.Press, a.Cfg.InHg = "inhg", false
	}
	a.E.InHg, a.E.HPa = a.Cfg.Press == "inhg", a.Cfg.Press == "hpa"
	a.E.Force, a.E.Tr.OwnPilot = a.Cfg.Runway, a.Cfg.Pilot
	a.setPilot()
	if a.Cfg.PTT.Joy > 0 { // setting from previous versions
		a.Cfg.JoyPTT, a.Cfg.PTT = a.Cfg.PTT, desktop.PTT{}
	}
	a.PttName, a.JoyName = desktop.KeyName(a.Cfg.PTT), desktop.KeyName(a.Cfg.JoyPTT)
}

// checkRadio corrects the callsign, the voices, the subtitles and the addresses (lock held).
func (a *Settings) checkRadio() {
	a.Cfg.Callsign = strings.Join(strings.Fields(strings.ReplaceAll(a.Cfg.Callsign, "|", " ")), " ")
	if a.Cfg.Callsign == "" {
		a.Cfg.Callsign = "Colt 1-1"
	}
	if voice.Packs[a.Cfg.Model].URL == "" || a.Cfg.Model != "leger" {
		a.Cfg.Model = "precis"
	}
	if a.Cfg.Lang != "fr" {
		a.Cfg.Lang = "en"
	}
	if a.Cfg.Subs == "non" { // previous versions
		a.Cfg.Subs, a.Cfg.SubsOff = "haut", true
	}
	if a.Cfg.Subs != "bas" && a.Cfg.Subs != "centre" {
		a.Cfg.Subs = "haut"
	}
	if dcs.SubSizes[a.Cfg.SubsSize] == 0 {
		a.Cfg.SubsSize = "moyen"
	}
	if a.Cfg.SrsAddr = strings.TrimSpace(a.Cfg.SrsAddr); a.Cfg.SrsAddr == "" {
		a.Cfg.SrsAddr = config.Local(config.Ports.Srs)
	}
	a.Cfg.GroupCode, a.Cfg.GroupAddr = srs.GroupCode(a.Cfg.GroupCode), strings.TrimSpace(a.Cfg.GroupAddr)
	a.Cfg.Volume, a.Cfg.Speed = geo.Clamp(a.Cfg.Volume, 0, 1.5), geo.Clamp(a.Cfg.Speed, 0.7, 1.6)
	a.Cfg.Threads = int(geo.Clamp(float64(a.Cfg.Threads), 1, 16))
}

// setField applies the airfield and the runway, or forgets them if they do not exist (lock held).
func (a *Settings) setField() {
	if m, n, ok := strings.Cut(a.Cfg.Field, "|"); ok && geo.FieldNamed(m, n) != nil {
		if f := geo.FieldNamed(m, n); f != a.E.F.Main() && !a.Field.Called {
			a.E.SetField(f)
		}
	} else {
		a.Cfg.Field = ""
	}
	if s := a.E.F.StripOf(a.Cfg.Runway); s == nil {
		a.Cfg.Runway = ""
	} else if s != a.E.F {
		a.E.Strips.SetStrip(s)
	}
}

// setCodes gives the engine the military codes, off if they are not valid (lock held).
func (a *Settings) setCodes() {
	if a.E.Codes.Auth = a.Cfg.Auth; a.E.Codes.Auth.On {
		if n, err := a.E.Codes.Auth.Normal(); err == nil {
			a.E.Codes.Auth = n
		} else {
			a.E.Codes.Auth.On = false
		}
	}
}

// checkWindow corrects the airfield looked up, the key of the window in DCS and the copilot
// (lock held).
func (a *Settings) checkWindow() {
	if m, n, ok := strings.Cut(a.Cfg.Look, "|"); a.Cfg.Look != cockpit.LookDep && a.Cfg.Look != cockpit.LookNear && (!ok || geo.FieldNamed(m, n) == nil) {
		a.Cfg.Look = ""
	}
	if !slices.Contains(dcs.PanelKeys, a.Cfg.Panel) {
		a.Cfg.Panel = dcs.PanelKeys[0]
	}
	if a.Cfg.Copilot != radio.CopRead && a.Cfg.Copilot != radio.CopAll {
		a.Cfg.Copilot = ""
	}
}

// setPlan applies the requested level and destination, or the filed flight plan (lock held).
func (a *Settings) setPlan() {
	a.Cfg.PlanLevel = int(geo.Clamp(float64(a.Cfg.PlanLevel), 0, 60000))
	a.E.Plans.Plan = model.FlightPlan{Level: a.Cfg.PlanLevel}
	if m, n, ok := strings.Cut(a.Cfg.PlanDest, "|"); ok {
		a.E.Plans.Plan.Dest = geo.FieldNamed(m, n)
	}
	if f := a.Plans.Book.Mine; f != nil {
		a.E.Plans.Plan = a.Plans.EnginePlan(f)
	}
}

// setPilot gives the engine the names the pilot may use (lock held).
func (a *Settings) setPilot() {
	p := a.E.Pilot("own", a.Cfg.Callsign)
	p.Names = []string{a.Cfg.Callsign}
	name := a.Cfg.Pilot
	if name == "" {
		name = a.Player
	}
	if n := phrase.RadioName(name); len(n) > 2 {
		p.Names = append(p.Names, n)
	}
}

// Reset starts a new session (source change or button).
func (a *Settings) Reset() {
	old := a.E
	a.Epoch++
	a.Field.Called = false
	a.Session.SaveFlight()
	a.Session.Fl, a.Session.Wait, a.Reviews.Ends, a.Reviews.Coach = nil, nil, nil, analysis.CoachState{}
	a.Control.Desk.Asks = nil
	if f := a.Plans.Book.Mine; f != nil { // the same plan is used again
		f.Told, f.Active, f.Closed = false, "", ""
	}
	a.E = atc.New(old.F)
	a.E.Tr.Own = nil
	a.E.Out, a.E.Miss, a.E.Teach, a.E.Grade, a.E.Light, a.E.Lost, a.E.Ranges.Book = old.Out, old.Miss, old.Teach, old.Grade, old.Light, old.Lost, old.Ranges.Book
	a.Scores.Fire = tactical.Firing{}
	a.LastWorld, a.WorldOK = time.Time{}, false
	a.Apply()
}

// SetPlayer keeps the player's name, accepted as a callsign.
func (a *Settings) SetPlayer(name string) {
	if name == "" || name == a.Player {
		return
	}
	a.Player = name
	used := a.Own().Callsign
	a.Apply()
	a.Own().Callsign = used
	if a.Rec != nil {
		a.Rec.Expect(a.E.Words())
	}
}
