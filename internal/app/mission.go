package app

import (
	"fmt"
	"strings"

	"ogma/internal/domain/atc/tactical"
	"ogma/internal/domain/geo"
)

func (a *App) missionView() map[string]any {
	e := a.e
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
