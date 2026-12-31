package app

import (
	"strings"
	"testing"
	"time"

	"ogma/internal/adapter/dcs"
)

func TestRights(t *testing.T) {
	a := newApp(t.TempDir())
	a.cfg.Source, a.dcsLive, a.ownDenied = "dcs", true, true
	yes, no := true, false
	now := time.Now()
	if a.rightsView(now) != nil {
		t.Error("indicator without data")
	}
	if _, s, _ := a.dcsState(); s != "DCS connecté, sans ta position" {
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
		a.rights = dcs.Rights{}
		if !a.onOverlay(dcs.ExportMsg{K: "e", Own: c.own, Obj: c.obj}) || !a.onOverlay(dcs.ExportMsg{K: "e", MP: c.mp, Host: c.host}) {
			t.Fatal("message not handled")
		}
		v := a.rightsView(time.Now())
		if c.who == "" {
			if v != nil {
				t.Error("indicator in single player:", v)
			}
		} else if v == nil || v["who"] != c.who || !strings.Contains(v["note"].(string), c.note) || v["own"] != *c.own || v["obj"] != *c.obj {
			t.Error(v, c.who, c.note)
		}
		if _, s, _ := a.dcsState(); !strings.Contains(s, c.state) {
			t.Error(s, c.state)
		}
		if a.rightsView(time.Now().Add(time.Minute)) != nil {
			t.Error("stale indicator shown")
		}
	}
}
