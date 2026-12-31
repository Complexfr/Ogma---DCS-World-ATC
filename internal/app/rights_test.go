package app

import (
	"strings"
	"testing"
	"time"

	"ogma/internal/adapter/dcs"
)

func TestRights(t *testing.T) {
	a := newApp(t.TempDir())
	a.Cfg.Source, a.DcsLive, a.OwnDenied = "dcs", true, true
	yes, no := true, false
	now := time.Now()
	if a.Rights.RightsView(now) != nil {
		t.Error("indicator without data")
	}
	if _, s, _ := a.Rights.DcsState(); s != "DCS connecté, sans ta position" {
		t.Error(s)
	}
	for _, c := range []struct {
		own, obj, mp, host *bool
		who, note, state   string
	}{
		{&yes, &yes, &yes, &no, "Ce serveur", "Tout est permis", "pas encore dans un avion"},
		{&yes, &no, &yes, &no, "Ce serveur", "sans information de trafic", "pas encore dans un avion"},
		{&no, &yes, &yes, &no, "Ce serveur", "ne te voit pas", "position bloquée"},
		{&no, &no, &yes, &no, "Ce serveur", "comme si tu étais seul", "position bloquée"},
		{&yes, &no, &yes, &yes, "Ton serveur", "sans information de trafic", "pas encore dans un avion"},
		{&yes, &yes, &no, &yes, "", "", "pas encore dans un avion"},
		{&yes, &yes, nil, nil, "Cette partie", "Tout est permis", "pas encore dans un avion"},
	} {
		a.Export = dcs.Rights{}
		if !a.Link.OnOverlay(dcs.ExportMsg{K: "e", Own: c.own, Obj: c.obj}) || !a.Link.OnOverlay(dcs.ExportMsg{K: "e", MP: c.mp, Host: c.host}) {
			t.Fatal("message not handled")
		}
		v := a.Rights.RightsView(time.Now())
		if c.who == "" {
			if v != nil {
				t.Error("indicator in single player:", v)
			}
		} else if v == nil || v["who"] != c.who || !strings.Contains(v["note"].(string), c.note) || v["own"] != *c.own || v["obj"] != *c.obj {
			t.Error(v, c.who, c.note)
		}
		if _, s, _ := a.Rights.DcsState(); !strings.Contains(s, c.state) {
			t.Error(s, c.state)
		}
		if a.Rights.RightsView(time.Now().Add(time.Minute)) != nil {
			t.Error("stale indicator shown")
		}
	}
}
