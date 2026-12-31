package app

import (
	"path/filepath"
	"sort"
	"strings"

	"ogma/internal/adapter/dcs"
	"ogma/internal/adapter/mission"
)

// createMission builds the mission and stores it in Saved Games, never replacing a
// file.
func (a *App) createMission(q mission.Ask) (map[string]any, error) {
	a.mu.Lock()
	lang := a.uiLang()
	a.mu.Unlock()
	b, brief, notes, err := mission.Make(q, func(s string) string { return trText(lang, s) })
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
	a.mu.Lock()
	a.miz = mission.Made{Name: v["file"].(string), B: b}
	a.mu.Unlock()
	return v, nil
}
