package app

import (
	"errors"
	"strings"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/adapter/desktop"
	"ogma/internal/adapter/online"
	"ogma/internal/adapter/voice"
	"ogma/internal/app/cockpit"
	"ogma/internal/app/core"
	"ogma/internal/app/multi"
	"ogma/internal/app/play"
	"ogma/internal/app/update"
	"ogma/internal/app/web"
	"ogma/internal/config"
	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/station"
)

// windowState is what the window asks for several times a second.
type windowState struct {
	web.Shown
	Version string              `json:"version"`
	DCSHelp string              `json:"dcsHelp"`
	Hooked  bool                `json:"hooked"`
	Sees    bool                `json:"sees"`
	Tacview string              `json:"tacview"`
	Online  update.OnlineInfo   `json:"online"`
	Phone   web.PhoneInfo       `json:"phone"`
	Copilot string              `json:"copilot"`
	Awacs   string              `json:"awacs"`
	Mission *play.MissionMark   `json:"mission"`
	Subs    string              `json:"subs"`
	IA      string              `json:"ia"`
	Ex      play.ExerciseInfo   `json:"ex"`
	Shared  *multi.SharedState  `json:"shared"`
	Voice   string              `json:"voice"`
	Dl      *core.Download      `json:"dl"`
	Mic     string              `json:"mic"`
	Level   float64             `json:"level"`
	Talking bool                `json:"talking"`
	PTT     string              `json:"ptt"`
	Joy     string              `json:"joy"`
	Joys    []string            `json:"joys"`
	Capture string              `json:"capture"`
	Phase   string              `json:"phase"`
	Rwy     string              `json:"rwy"`
	Tac     play.Tactical       `json:"tac"`
	Shut    string              `json:"shut"`
	Trans   string              `json:"trans"`
	Rights  *cockpit.RightsInfo `json:"rights"`
	Source  string              `json:"source"`
	Look    map[string]string   `json:"look"`
	Radio   core.RadioInfo      `json:"radio"`
	Defects int                 `json:"defects"`
	Learned string              `json:"learned"`
	Diag    any                 `json:"diag"`
}

// state is the state of the window; since is the last message it has.
func (a *App) state(since int) windowState {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	_, _, help := a.Rights.DcsState()
	_, rights := a.Rights.Sight(time.Now())
	p := a.Own()
	lvl := 0.0
	if a.Mic != nil {
		lvl = a.Mic.Level()
	}
	return windowState{
		Shown:   a.shown(since),
		Version: online.Version, Online: a.Updates.OnlineView(),
		DCSHelp: help, Hooked: a.Hooked, Sees: a.E.Tr.SeesOthers, Tacview: a.Link.TacStatus, Rights: rights, Source: a.Cfg.Source,
		Phone: a.Phone.PhoneView(), Shared: a.Sharing.SharedView(), Radio: a.RadioView(), Look: a.Field.LookView(),
		Copilot: a.Cfg.Copilot, Awacs: a.E.SideName(station.Awacs), IA: a.Wingmates.IaText(), Subs: a.OverlayText(),
		Mission: a.Campaigns.MissionView(), Ex: a.Exercises.ExerciseView(), Tac: a.Raid.TacView(),
		Voice: a.VoiceOK, Dl: a.Dl, Mic: a.MicErr, Level: lvl, Talking: a.Talking,
		PTT: a.Settings.PttName, Joy: a.Settings.JoyName, Joys: desktop.Joys.Names(), Capture: a.Voices.Capture,
		Phase: p.Phase, Rwy: p.Rwy, Shut: a.E.ShutView(), Trans: a.E.TransView(),
		Defects: len(a.Defects.List), Learned: nlu.Learned.Count(), Diag: a.Reports.Diagnose(time.Now()),
	}
}

// shown is the part of the state that the phone shows too (lock held).
func (a *App) shown(since int) web.Shown {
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
	var own *core.Point
	if a.E.Tr.Own != nil {
		own = new(core.ToPoint(a.E.Tr.Own, a.Cfg.Callsign))
	}
	color, dcs, _ := a.Rights.DcsState()
	arr, dep := a.E.Runways()
	return web.Shown{
		Log: l, Last: a.N, Traffic: tr, Ships: ships, Own: own, DCS: dcs, DCSColor: color, Hint: a.hint,
		Zones: a.Areas.ZoneView(), Path: a.pathView(), Arr: arr, Dep: dep,
		Wind: model.Trim(a.E.WindText()), QNH: model.Trim(a.E.QnhText()), Wx: model.Trim(a.E.WxText()),
		Field: core.FieldView(a.E, a.E.F, a.Own()), Check: a.Crew.CheckView(),
	}
}

// pathView is the route given by ATC: taxi route on the ground or heading in flight.
func (a *App) pathView() web.Path {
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
			at(o.Pos.Add(geo.DirVec(p.VecHdg).Mul(config.Window.HeadingLine)))
		case !o.Ground && e.F.Point(p.Via) != nil:
			at(o.Pos)
			at(e.F.Point(p.Via).Pos)
		}
	}
	near := []web.Place{}
	for _, f := range geo.Fields {
		if f.Map == e.F.Map && f != e.F.Main() {
			if v := e.FieldPos(f); v.Len() < config.Maps.Edge {
				near = append(near, web.Place{Name: f.Name, X: v.X / geo.Nm, Y: v.Y / geo.Nm})
			}
		}
	}
	return web.Path{L: l, Fields: near}
}

// lookField shows another airfield without touching the one ATC follows.
func (a *App) lookField(id string) (v core.FieldInfo, err error) {
	m, n, _ := strings.Cut(id, "|")
	f := geo.FieldNamed(m, n)
	if f == nil {
		return v, errors.New("terrain inconnu")
	}
	a.Mu.Lock()
	defer a.Mu.Unlock()
	e := a.E
	if f != e.F {
		e = atc.New(f)
	}
	v = core.FieldView(e, f, &model.Pilot{})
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
	v.ILSText = new(strings.Join(ils, ", "))
	return v, nil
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
	return map[string]any{"config": a.Cfg, "in": in, "out": out, "profiles": prof, "download": size, "fields": list, "dir": a.Dir, "aid": a.Aid.View()}
}
