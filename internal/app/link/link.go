// Package link receives what DCS and Tacview send.
package link

import (
	"log"
	"slices"
	"strings"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/adapter/desktop"
	"ogma/internal/adapter/srs"
	"ogma/internal/app/cockpit"
	"ogma/internal/app/core"
	"ogma/internal/app/multi"
	"ogma/internal/app/play"
	"ogma/internal/app/radio"
	"ogma/internal/app/voices"
	"ogma/internal/app/web"
	"ogma/internal/config"
	"ogma/internal/domain/aircraft"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/traffic"
)

// Link receives what DCS and Tacview send.
type Link struct {
	*core.Base
	Boards    *cockpit.Boards
	Areas     *cockpit.Areas
	Sky       *cockpit.Sky
	Channels  *cockpit.Channels
	Field     *cockpit.Field
	Wingmates *cockpit.Wingmates
	Sharing   *multi.Sharing
	Scores    *radio.Scores
	Radio     *radio.Radio
	Voices    *voices.Voices
	Settings  *play.Settings
	Panel     *web.Panel

	LastDCS     time.Time
	LastTacSeen time.Time
	TacStatus   string
	tacLogged   string
	tacStop     chan struct{}
}

func (a *Link) OnExport(m dcs.ExportMsg) {
	if a.OnOverlay(m) {
		return
	}
	a.Mu.Lock()
	defer a.Mu.Unlock()
	now := time.Now()
	a.LastDCS = now
	a.takeOver()
	if a.Cfg.Source != "dcs" {
		return
	}
	switch m.K {
	case "s":
		a.OwnDenied = true
	case "o":
		a.ownAircraft(m, now)
	case "b":
		a.Scores.Shots(m, now)
		a.Wingmates.Missiles(m, now)
	case "g":
		l, _ := m.Objects()
		a.Scores.Fire.Targets = l
	case "w":
		a.world(m, now)
	}
}

// takeOver handles the first data since startup or a dropout: DCS takes over from the
// simulator. Going back to the simulator by hand remains possible afterwards (lock held).
func (a *Link) takeOver() {
	if a.DcsLive {
		return
	}
	a.DcsLive = true
	if a.Paused {
		a.Paused = false // just resuming: the session continues
		return
	}
	if a.Cfg.Source != "dcs" {
		a.Cfg.Source = "dcs"
		a.Settings.Reset()
		a.Save()
	}
	a.Add("info", "DCS connecté.", "")
}

// ownAircraft receives the state of the player's aircraft (lock held).
func (a *Link) ownAircraft(m dcs.ExportMsg, now time.Time) {
	a.OwnDenied, a.LastOwn = false, now
	if m.Heli {
		aircraft.Rotor(m.Type)
	}
	if a.Cfg.Pilot == "" && m.Pilot != "" {
		a.E.Tr.OwnPilot = m.Pilot
	}
	a.Settings.SetPlayer(m.Pilot)
	if m.Type != a.Plane {
		a.Sets = nil
	}
	a.Plane, a.LinkV, a.Devices, a.Raw = m.Type, m.V, m.RN, nil
	if m.R != nil && len(*m.R) > 0 {
		a.Raw = *m.R
		a.Sets, a.RadiosAt, a.LuaRadios, a.RadioSrc = srs.CockpitRadios(m.Type, a.Raw), now, now, "DCS"
	}
	a.LogRadios()
	me := traffic.Obs{ID: m.ID, Side: m.Side, Type: m.Type, Pilot: m.Pilot, Lat: m.Lat, Lon: m.Lon, AltM: m.Alt, AGLm: max(m.AGL, 0)}
	a.E.Tr.SetOwn(me, now)
	a.OwnID = m.ID
	if a.Sharing.Sh != nil {
		me.ID = "x" + m.ID
		a.Sharing.Sh.Put(me, now, false)
	}
	a.instruments(m, now)
}

// instruments reads the weather around the player's aircraft, its bank and its gear (lock held).
func (a *Link) instruments(m dcs.ExportMsg, now time.Time) {
	// The exported wind is the one at the aircraft: it is only used at low altitude.
	a.Sky.StaleWeather(now)
	a.Channels.StalePresets(now)
	a.Boards.StaleAwacs(now)
	a.Areas.StaleAreas(now)
	if m.WN != nil && m.WE != nil && !a.GroundWind && (m.AGL < 150 || !a.E.WindOK) {
		a.Sky.SetWind(*m.WN, *m.WE)
	}
	if q := m.MmHg * geo.HpaMmHg; q > 900 && q < 1085 {
		a.E.QNH = q
	}
	if m.Bank != nil {
		a.E.SetBank(*m.Bank)
	}
	if m.Gear != nil {
		a.E.SetGear(*m.Gear)
	}
	if m.TOD > 0 {
		a.E.TOD, a.E.TODAt = m.TOD, now
	}
}

// world receives the other aircraft and the ships (lock held).
func (a *Link) world(m dcs.ExportMsg, now time.Time) {
	a.LastWorld, a.WorldOK = now, m.OK != nil && *m.OK
	l, ships := m.Objects()
	for _, o := range ships {
		a.Sharing.Put(o, now, true)
	}
	if now.Sub(a.LastTac) < config.Dcs.Live {
		return // Tacview takes priority: avoids duplicates
	}
	for _, o := range l {
		a.Sharing.Put(o, now, false)
	}
}

// StopTacview closes the connection to Tacview (lock held).
func (a *Link) StopTacview() {
	if a.tacStop != nil {
		close(a.tacStop)
		a.tacStop = nil
	}
}

// StartTacview connects to Tacview according to the settings (lock held).
func (a *Link) StartTacview() {
	a.StopTacview()
	a.TacStatus = "désactivé"
	addr, pw, auto := a.Cfg.Tacview, a.Cfg.TacviewPw, false
	if !a.Cfg.TacviewOn || addr == "" {
		addr, pw, auto = dcs.LocalTacview, "", true
	}
	stop := make(chan struct{})
	a.tacStop = stop
	a.Life.Go(func() {
		dcs.RunTacview(addr, pw, stop, func(l, ships []traffic.Obs, author string) {
			a.Mu.Lock()
			defer a.Mu.Unlock()
			if a.tacStop != stop || auto && !a.LocalTac(l, author) || a.Cfg.Source != "dcs" {
				return
			}
			now := time.Now()
			if !auto || len(l) > 1 {
				a.LastTac = now
			}
			if now.Sub(a.LastWorld) > config.Dcs.Live {
				for _, o := range ships {
					a.Sharing.Put(o, now, true)
				}
			}
			for _, o := range l {
				if now.Sub(a.LastOwn) > config.Dcs.Live && o.Pilot != "" && strings.EqualFold(o.Pilot, a.E.Tr.OwnPilot) {
					a.E.Tr.SetOwn(o, now)
					if a.Sharing.Sh != nil {
						a.Sharing.Sh.Put(o, now, false)
					}
					continue
				}
				a.Sharing.Put(o, now, false)
			}
		}, func(s string) {
			a.Mu.Lock()
			defer a.Mu.Unlock()
			if a.tacStop == stop && a.TacStatus != s {
				a.TacStatus = s
				if s != "connexion…" && s != a.tacLogged { // a failure repeated every 3 s is only logged once
					a.tacLogged = s
					log.Print("Tacview: ", s)
				}
			}
		})
	})
}

// LocalTac tells whether the local Tacview stream is useful (lock held): the Ogma
// link is silent and your aircraft is in the stream. It then takes over from the
// simulator, once per connection.
func (a *Link) LocalTac(l []traffic.Obs, author string) bool {
	if a.DcsLive {
		return false
	}
	name := a.Cfg.Pilot
	if name == "" {
		name = author
	}
	if name == "" || !slices.ContainsFunc(l, func(o traffic.Obs) bool { return strings.EqualFold(o.Pilot, name) }) {
		return false
	}
	if !a.TacLive {
		a.TacLive = true
		if a.Cfg.Source != "dcs" {
			a.Cfg.Source = "dcs"
			a.Settings.Reset()
			a.Save()
		}
		a.Add("info", "DCS connecté par Tacview.", "")
	}
	a.LastTacSeen = time.Now()
	a.E.Tr.OwnPilot = name
	a.Settings.SetPlayer(name)
	return true
}

// WatchDCS checks whether the game is running and the link is installed.
func (a *Link) WatchDCS() {
	for ok := true; ok; ok = a.Life.Pause(config.Dcs.LinkEvery) {
		run, hook := desktop.DcsRunning(), false
		for _, d := range dcs.DcsProfiles() {
			hook = hook || dcs.HookInstalled(d)
		}
		a.Mu.Lock()
		a.DcsRunning, a.Hooked = run, hook
		if a.Paused && !run {
			a.Paused = false
			a.Add("info", "DCS fermé. Ogma se reconnectera tout seul.", "")
		}
		a.Mu.Unlock()
	}
}

// OnOverlay handles messages from the display script; true if it was one of them.
func (a *Link) OnOverlay(m dcs.ExportMsg) bool {
	// "w" and "b" are also used by OgmaExport.lua, for aircraft and weapons. Only its
	// messages carry a list, even an empty one.
	if m.L != nil {
		return false
	}
	switch m.K {
	case "h":
		a.Mu.Lock()
		a.OverlayAt, a.OverlayOK = time.Now(), m.OK != nil && *m.OK
		a.Mu.Unlock()
	case "c":
		if m.Own == nil || !*m.Own { // other players: Shared mode only
			a.Mu.Lock()
			sh := a.Sharing.Sh
			a.Mu.Unlock()
			if sh != nil {
				sh.Chat(m.Pilot, m.ID, strings.Join(strings.Fields(m.Text), " "))
			}
			return true
		}
		a.Mu.Lock()
		a.Radio.ChatAt, a.Radio.ChatID = time.Now(), m.ID
		a.Mu.Unlock()
		a.Voices.Hear(strings.Join(strings.Fields(m.Text), " "), "chat du jeu")
	case "y":
		a.Mu.Lock()
		a.Sharing.OnCrew(m.Who)
		a.Mu.Unlock()
	case "w", "q":
		a.Mu.Lock()
		a.Panel.Window.On(m)
		a.Mu.Unlock()
	case "b":
		a.Panel.PanelClick(m.ID, m.Text)
	case "x":
		a.Mu.Lock()
		a.Wingmates.Ia.State, a.Wingmates.Ia.At = m.Text, time.Now()
		a.Mu.Unlock()
	case "e":
		a.Mu.Lock()
		a.Export.Set(m, time.Now())
		a.Mu.Unlock()
	case "t":
		a.Mu.Lock()
		a.Field.OnTheatre(m.Text)
		a.Mu.Unlock()
	case "z":
		a.Areas.OnArea(m)
	case "a":
		a.Mu.Lock()
		a.Boards.OnAwacs(m)
		a.Mu.Unlock()
	case "p":
		a.Channels.OnPresets(m)
	case "m":
		a.Mu.Lock()
		a.Sky.OnWeather(m)
		a.Mu.Unlock()
	default:
		return false
	}
	return true
}
