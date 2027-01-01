package app

import (
	"strings"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/adapter/desktop"
	"ogma/internal/adapter/online"
	"ogma/internal/adapter/voice"
	"ogma/internal/app/core"
	"ogma/internal/config"
	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/station"
)

func (a *App) state(since int) map[string]any {
	a.Mu.Lock()
	defer a.Mu.Unlock()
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
	var own any
	if a.E.Tr.Own != nil {
		own = core.ToPoint(a.E.Tr.Own, a.Cfg.Callsign)
	}
	color, dcs, help := a.Rights.DcsState()
	_, rights := a.Rights.Sight(time.Now())
	p := a.Own()
	arr, dep := a.E.Runways()
	lvl := 0.0
	if a.Mic != nil {
		lvl = a.Mic.Level()
	}
	return map[string]any{"version": online.Version, "log": l, "last": a.N, "traffic": tr, "ships": ships, "own": own, "dcs": dcs, "dcsColor": color, "dcsHelp": help, "hooked": a.Hooked, "sees": a.E.Tr.SeesOthers, "tacview": a.Link.TacStatus,
		"online": a.Updates.OnlineView(), "phone": a.Phone.PhoneView(), "check": a.Crew.CheckView(), "copilot": a.Cfg.Copilot, "awacs": a.E.SideName(station.Awacs), "mission": a.Campaigns.MissionView(), "subs": a.OverlayText(), "ia": a.Wingmates.IaText(), "hint": a.hint, "zones": a.Areas.ZoneView(), "ex": a.Exercises.ExerciseView(), "path": a.pathView(), "shared": a.Sharing.SharedView(), "voice": a.VoiceOK, "dl": a.Dl, "mic": a.MicErr, "level": lvl, "talking": a.Talking, "ptt": a.Settings.PttName, "joy": a.Settings.JoyName, "joys": desktop.Joys.Names(), "capture": a.Voices.Capture, "phase": p.Phase, "rwy": p.Rwy,
		"tac": a.Raid.TacView(), "shut": a.E.ShutView(), "arr": arr, "dep": dep, "wind": model.Trim(a.E.WindText()), "qnh": model.Trim(a.E.QnhText()), "trans": a.E.TransView(), "rights": rights, "wx": model.Trim(a.E.WxText()), "source": a.Cfg.Source, "field": core.FieldView(a.E, a.E.F, p), "look": a.Field.LookView(), "radio": a.RadioView(), "defects": len(a.Defects.List), "learned": nlu.Learned.Count(), "diag": a.Reports.Diagnose(time.Now())}
}

// fieldView describes the active airfield for the interface map. pathView is the
// route given by ATC: taxi route on the ground or heading in flight.
func (a *App) pathView() map[string]any {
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
	near := []map[string]any{}
	for _, f := range geo.Fields {
		if f.Map == e.F.Map && f != e.F.Main() {
			if v := e.FieldPos(f); v.Len() < config.Maps.Edge {
				near = append(near, map[string]any{"name": f.Name, "x": v.X / geo.Nm, "y": v.Y / geo.Nm})
			}
		}
	}
	return map[string]any{"l": l, "fields": near}
}

// lookField shows another airfield without touching the one ATC follows.
func (a *App) lookField(id string) map[string]any {
	m, n, _ := strings.Cut(id, "|")
	f := geo.FieldNamed(m, n)
	if f == nil {
		return map[string]any{"error": "terrain inconnu"}
	}
	a.Mu.Lock()
	defer a.Mu.Unlock()
	e := a.E
	if f != e.F {
		e = atc.New(f)
	}
	v := core.FieldView(e, f, &model.Pilot{})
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
	v["ilsText"] = strings.Join(ils, ", ")
	return v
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
	return map[string]any{"config": a.Cfg, "in": in, "out": out, "profiles": prof, "download": size, "fields": list, "dir": a.Dir}
}
