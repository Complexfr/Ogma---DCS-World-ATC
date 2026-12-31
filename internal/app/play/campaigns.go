package play

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"ogma/internal/adapter/dcs"
	"ogma/internal/adapter/mission"
	"ogma/internal/app/core"
	"ogma/internal/domain/atc/tactical"
	"ogma/internal/domain/geo"
)

// Campaigns runs the campaign and creates its missions.
type Campaigns struct {
	*core.Base

	Current *Campaign
	Miz     mission.Made // last mission created
}

func (a *Campaigns) MissionView() map[string]any {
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
	return map[string]any{"text": t, "on": m.Step > 0, "x": at.X / geo.Nm, "y": at.Y / geo.Nm}
}

// CreateMission builds the mission and stores it in Saved Games, never replacing a
// file.
func (a *Campaigns) CreateMission(q mission.Ask) (map[string]any, error) {
	a.Mu.Lock()
	lang := a.UiLang()
	a.Mu.Unlock()
	b, brief, notes, err := mission.Make(q, func(s string) string { return core.TrText(lang, s) })
	if err != nil {
		return nil, err
	}
	n := q.Name
	if strings.TrimSpace(n) == "" {
		n = q.From + " " + q.Plane
	}
	base := mission.File(n)
	v := map[string]any{"brief": brief, "notes": notes, "file": base + ".miz"}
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
		v["path"], v["file"] = path, filepath.Base(path)
		// Dedicated server on this PC: it reads its own missions folder.
		if q.Host || q.Seats > 1 {
			for _, d := range l[1:] {
				if mission.Dedicated(d) {
					if p, err := mission.WriteMission(d, base, b); err == nil {
						v["server"] = p
					}
				}
			}
		}
	}
	a.Mu.Lock()
	a.Miz = mission.Made{Name: v["file"].(string), B: b}
	a.Mu.Unlock()
	return v, nil
}
