package play

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/adapter/mission"
	"ogma/internal/app/core"
	"ogma/internal/config"
	"ogma/internal/domain/aircraft"
	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/atc/tactical"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// CampTick watches the mission, once per second (lock held).
func (a *Campaigns) CampTick(now time.Time) {
	c := a.Current
	if c == nil {
		return
	}
	a.E.Camp = nil
	if !c.On() || !c.Next.Made || a.Cfg.Source != "dcs" {
		return
	}
	w, m := &c.watch, &c.Next
	last, here := a.campUnits(w, m, c.Tag())
	if len(w.seen) == 0 {
		return // another mission
	}
	live := now.Sub(last) < config.Campaign.Live && (here > 0 || a.E.Tr.Own != nil)
	was := m.Seen
	a.campFlight(w, m, live, now)
	if live && m.Seen.Flown {
		m.Seen.Kills, m.Seen.Targets = w.destroyed(now)
	}
	if m.Seen != was {
		c.save()
	}
	order := *m
	a.E.Camp = func(e *desk.State, bears func(geo.Vec) string) string { return campOrder(e, &order, bears) }
	a.campRadio(m, w, now)
}

// campUnits notes the mission's units, marked by tag. last is the time of the last picture of
// the world, here the number of units in it (lock held).
func (a *Campaigns) campUnits(w *campWatch, m *campMission, tag string) (last time.Time, here int) {
	if w.seen == nil {
		w.seen, w.near = map[string]time.Time{}, map[string]bool{}
	}
	tr := a.E.Tr
	for _, l := range []map[string]*traffic.Track{tr.Others, tr.Ships} {
		for _, t := range l {
			if t.Seen.After(last) {
				last = t.Seen
			}
			if !strings.Contains(t.Pilot, tag+"-") {
				continue
			}
			here++
			if w.unit(t, tr.Own) {
				m.Seen = CampSeen{}
			}
		}
	}
	return
}

// campFlight notes the take-off, the landing or the loss of the player's aircraft; live: DCS
// still shows the mission (lock held).
func (a *Campaigns) campFlight(w *campWatch, m *campMission, live bool, now time.Time) {
	o := a.E.Tr.Own
	if o == nil {
		if live && w.air && m.Seen.Flown && now.Sub(w.ownAt) > config.Campaign.LostAfter {
			m.Seen.Lost, w.air = true, false
		}
		return
	}
	w.ownAt = now
	if w.air = !o.Ground; w.air {
		if w.upAt.IsZero() {
			w.upAt = now
		}
		w.gndAt = time.Time{}
		if now.Sub(w.upAt) > config.Campaign.UpFor {
			m.Seen.Flown, m.Seen.Lost, m.Seen.Landed = true, false, ""
		}
	} else if m.Seen.Flown && o.GS < 30 {
		a.campLanding(w, m, now)
		w.upAt = time.Time{}
	}
}

// campLanding names the airfield where the player has been stopped or slow for five seconds
// (lock held).
func (a *Campaigns) campLanding(w *campWatch, m *campMission, now time.Time) {
	if w.gndAt.IsZero() {
		w.gndAt = now
	}
	if now.Sub(w.gndAt) > config.Campaign.Landed && m.Seen.Landed == "" {
		lat, lon := a.E.F.Geo(a.E.Tr.Own.Pos)
		if f, d := geo.NearestMap(lat, lon, a.E.Theatre.Map, a.E.F.Map); f != nil && d < config.Campaign.AtField {
			m.Seen.Landed = f.Name
		}
	}
}

// Campaigns runs the campaign and creates its missions.
type Campaigns struct {
	*core.Base

	Current *Campaign
	Miz     mission.Made // last mission created
}

// campSpoken is the briefing to listen to on the page, seen from the departure airfield.
func (a *Campaigns) campSpoken(m *campMission) string {
	from := geo.FieldNamed(a.Current.Ask.Map, m.From)
	if from == nil {
		return ""
	}
	e := atc.New(from)
	e.French = a.E.French
	s := campText(e.State, m, func(v geo.Vec) string {
		v = v.Sub(e.F.Center())
		return "heading " + e.Mag(v.Hdg()) + ", " + phrase.Miles(v.Len())
	})
	return e.InFrench(station.Awacs, "tasking, "+s, "")
}

// campRadio announces the steps: the AWACS in flight, tower on the ground.
func (a *Campaigns) campRadio(m *campMission, w *campWatch, now time.Time) {
	e, o := a.E, a.E.Tr.Own
	if o == nil || !m.Seen.Flown {
		return
	}
	if m.Seen.Landed != "" && w.told != "sol" {
		g := m.Guess()
		if g == "" {
			return
		}
		w.told = "sol"
		p := a.Own()
		say := map[string]string{CpOK: "mission accomplished", CpPartial: "mission partly accomplished", CpFail: "mission not accomplished"}[g]
		if m.Kind == CpStrike {
			say += fmt.Sprintf(", %d of 6 vehicles destroyed", m.Seen.Targets)
		} else if m.Foes > 0 {
			say += fmt.Sprintf(", %d of %d hostile fighters destroyed", m.Seen.Kills, m.Foes)
		}
		q := *p
		if q.Svc != station.Ground && q.Svc != station.Approach {
			q.Svc = station.Tower
		}
		e.Banter.Talks = append(e.Banter.Talks, &model.Talk{F: e.F, Svc: q.Svc, At: now.Add(config.Campaign.Briefing), Lines: []model.Line{e.Banter.LineOf(q.Svc, e.F.Name+" "+station.Names[q.Svc], p.Callsign, p.Callsign+", message from operations, "+say+", welcome back", false, e.SeatVoice(&q))}})
		return
	}
	done := m.Kind == CpStrike && m.Seen.Targets >= 6 || m.Kind != CpFerry && m.Kind != CpStrike && m.Seen.Kills >= m.Foes
	if done && !o.Ground && w.told == "" {
		w.told = "vol"
		what := "all hostile fighters destroyed"
		if m.Kind == CpStrike {
			what = "enemy column destroyed"
		}
		e.Tasks.CampSay = what + ", mission accomplished, return to " + m.To
	}
}

// ---- Page --------------------------------------------------------------------------

// CampInfo is what the page of the campaign shows.
type CampInfo struct {
	On bool `json:"on"`
	*CampState
}

// CampState is the campaign being flown.
type CampState struct {
	C     *Campaign `json:"c"`
	Guess string    `json:"guess"`
	Voice string    `json:"voice"`
	Plane string    `json:"plane"`
	Speak *string   `json:"speak,omitempty"` // briefing of a mission that is ready
}

func (a *Campaigns) CampView() CampInfo {
	c := a.Current
	if c.ID == "" {
		return CampInfo{}
	}
	v := CampInfo{true, &CampState{C: c, Guess: c.Next.Guess(), Voice: a.VoiceOK, Plane: aircraft.Of(c.Ask.Plane).Name}}
	if c.On() && c.Next.Made {
		v.Speak = new(a.campSpoken(&c.Next))
	}
	return v
}

// target is the mission to create next, number n of the campaign id; on is false without a campaign.
func (a *Campaigns) target() (q mission.Ask, id string, n int, on bool) {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	if !a.Current.On() {
		return
	}
	return a.Current.Target(), a.Current.ID, a.Current.Next.N, true
}

// CampDo runs a page action (without the lock).
func (a *Campaigns) CampDo(do, arg string) (*NewMission, error) {
	switch do {
	case "new":
		var q CampAsk
		if json.Unmarshal([]byte(arg), &q) != nil {
			return nil, errors.New("Réglages illisibles.")
		}
		a.Mu.Lock()
		defer a.Mu.Unlock()
		if a.Current.On() {
			return nil, errors.New("Une campagne est déjà en cours.")
		}
		c, err := NewCampaign(a.Current.Path, q)
		if err != nil {
			return nil, err
		}
		a.Current = c
		c.save()
	case "stop":
		a.Mu.Lock()
		defer a.Mu.Unlock()
		a.Current = &Campaign{Path: a.Current.Path}
		a.Current.save()
	case "result":
		a.Mu.Lock()
		defer a.Mu.Unlock()
		return nil, a.Current.Settle(arg)
	case "make":
		q, id, n, on := a.target()
		if !on {
			return nil, errors.New("Aucune campagne en cours.")
		}
		v, err := a.CreateMission(q)
		if err != nil {
			return nil, err
		}
		a.Mu.Lock()
		defer a.Mu.Unlock()
		if c := a.Current; c.ID == id && c.Next.N == n {
			m := &c.Next
			m.Made, m.Brief = true, v.Brief
			m.Path = v.Path
			m.Seen, c.watch = CampSeen{}, campWatch{}
			if q.Strike != nil {
				m.Lat, m.Lon = q.Strike.Lat, q.Strike.Lon
			}
			c.save()
		}
		return v, nil
	default:
		return nil, errors.New("Action inconnue.")
	}
	return nil, nil
}

// MissionMark is the mission in progress on the map.
type MissionMark struct {
	Text string  `json:"text"`
	On   bool    `json:"on"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
}

func (a *Campaigns) MissionView() *MissionMark {
	e := a.E
	m := e.Tasks.Mission
	if m == nil || e.Tr.Own == nil {
		return nil
	}
	t := map[string]string{tactical.MisRescue: "Sauvetage", tactical.MisFerry: "Convoyage", tactical.MisVIP: "Transport de passager", tactical.MisRecon: "Reconnaissance"}[m.Kind]
	at := geo.Vec{}
	switch {
	case m.Dest != nil && m.From != nil && m.Step < 2:
		at = e.FieldPos(m.From)
		t += ", prise en charge à " + m.From.Name + ", puis " + m.Dest.Name
	case m.Dest != nil:
		at = e.FieldPos(m.Dest)
		t += " vers " + m.Dest.Name
	default:
		at = m.Pos(e.State)
	}
	v := at.Sub(e.Tr.Own.Pos)
	t += fmt.Sprintf(", cap %s, %.0f NM", strings.TrimSpace(e.Mag(v.Hdg())), v.Len()/geo.Nm)
	return &MissionMark{t, m.Step > 0, at.X / geo.Nm, at.Y / geo.Nm}
}

// NewMission is a mission just written.
type NewMission struct {
	Brief  string   `json:"brief"`
	Notes  []string `json:"notes"`
	File   string   `json:"file"`
	Path   string   `json:"path,omitempty"`   // not without DCS on this PC
	Server string   `json:"server,omitempty"` // copy for the dedicated server
}

// CreateMission builds the mission and stores it in Saved Games, never replacing a
// file.
func (a *Campaigns) CreateMission(q mission.Ask) (*NewMission, error) {
	lang := core.Locked(a.State, a.UiLang)
	b, brief, notes, err := mission.Make(q, func(s string) string { return core.TrText(lang, s) })
	if err != nil {
		return nil, err
	}
	n := q.Name
	if strings.TrimSpace(n) == "" {
		n = q.From + " " + q.Plane
	}
	base := mission.File(n)
	v := &NewMission{Brief: brief, Notes: notes, File: base + ".miz"}
	l := dcs.DcsProfiles()
	sort.SliceStable(l, func(i, j int) bool {
		if a, b := mission.Dedicated(l[i]), mission.Dedicated(l[j]); a != b {
			return b // the DCS you actually fly in goes first
		}
		return mission.Used(l[i]).After(mission.Used(l[j]))
	})
	if len(l) > 0 {
		path, err := mission.WriteMission(l[0], base, b)
		if err != nil {
			return nil, err
		}
		v.Path, v.File = path, filepath.Base(path)
		// Dedicated server on this PC: it reads its own missions folder.
		if q.Host || q.Seats > 1 {
			for _, d := range l[1:] {
				if mission.Dedicated(d) {
					if p, err := mission.WriteMission(d, base, b); err == nil {
						v.Server = p
					}
				}
			}
		}
	}
	a.Under(func() { a.Miz = mission.Made{Name: v.File, B: b} })
	return v, nil
}
