package app

import (
	"slices"
	"strings"
	"testing"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/app/cockpit"
)

func TestRights(t *testing.T) {
	a := newApp(t.TempDir())
	a.Cfg.Source, a.DcsLive, a.OwnDenied = "dcs", true, true
	yes, no := true, false
	see := func(at time.Time) *cockpit.RightsInfo { _, v := a.Rights.Sight(at); return v }
	now := time.Now()
	if see(now) != nil {
		t.Error("indicator without data")
	}
	if _, s, _ := a.Rights.DcsState(); s != "DCS connecté, sans ta position" {
		t.Error(s)
	}
	for _, c := range []struct {
		own, obj, mp, host *bool
		who, note, state   string
	}{
		{&yes, &yes, &yes, &no, "Ce serveur", "séparer de tout", "pas encore dans un avion"},
		{&yes, &no, &yes, &no, "Ce serveur", "sans qu'il les voie", "pas encore dans un avion"},
		{&no, &yes, &yes, &no, "Ce serveur", "ne peut pas te séparer", "position bloquée"},
		{&no, &no, &yes, &no, "Ce serveur", "ne sépare personne", "position bloquée"},
		{&yes, &no, &yes, &yes, "Ton serveur", "sans qu'il les voie", "pas encore dans un avion"},
		{&yes, &yes, &no, &yes, "", "", "pas encore dans un avion"},
		{&yes, &yes, nil, nil, "Cette partie", "séparer de tout", "pas encore dans un avion"},
	} {
		a.Export = dcs.Rights{}
		if !a.Link.OnOverlay(dcs.ExportMsg{K: "e", Own: c.own, Obj: c.obj}) || !a.Link.OnOverlay(dcs.ExportMsg{K: "e", MP: c.mp, Host: c.host}) {
			t.Fatal("message not handled")
		}
		v := see(time.Now())
		if c.who == "" {
			if v != nil {
				t.Error("indicator in single player:", v)
			}
		} else if v == nil || v.Who != c.who || !strings.Contains(v.Note, c.note) || v.Own != *c.own || v.Obj != *c.obj {
			t.Error(v, c.who, c.note)
		}
		if _, s, _ := a.Rights.DcsState(); !strings.Contains(s, c.state) {
			t.Error(s, c.state)
		}
		if see(time.Now().Add(time.Minute)) != nil {
			t.Error("stale indicator shown")
		}
	}
}

// The indicator says whom ATC can keep apart, friends included.
func TestSight(t *testing.T) {
	a := newApp(t.TempDir())
	a.Cfg.Source, a.DcsLive = "dcs", true
	yes, no := true, false
	var names []string
	group := false
	a.Rights.Located = func() ([]string, bool) { return names, group }
	set := func(own, obj *bool) {
		a.Link.OnOverlay(dcs.ExportMsg{K: "e", Own: own, Obj: obj})
		a.Link.OnOverlay(dcs.ExportMsg{K: "e", MP: &yes, Host: &no})
	}
	check := func(level, title, note string) {
		t.Helper()
		s, _ := a.Rights.Sight(time.Now())
		if s.Level != level || s.Title != title || !strings.Contains(s.Note, note) {
			t.Errorf("%+v, want %s, %s, %s", s, level, title, note)
		}
		if l := strings.Join(a.Panel.PanelBody(time.Now()), "|"); !strings.Contains(l, a.SubTr(title)) {
			t.Error("not in the window of the game:", l)
		}
		colour := map[string]string{"all": "g", "friends": "b", "own": "a", "others": "v", "none": "r"}[level]
		if l := a.Panel.PanelBody(time.Now()); !slices.Contains(l, colour+a.SubTr(s.Brief)) {
			t.Errorf("no %s line %q in the window of the game: %q", colour, s.Brief, l)
		}
	}
	set(&yes, &yes)
	check("all", "L'ATC voit tous les avions", "tout le trafic")
	set(&yes, &no)
	check("own", "L'ATC ne voit que toi", "En mode Entre amis")
	group = true
	check("own", "L'ATC ne voit que toi", "Aucun ami n'envoie")
	names = []string{"Viper", "Tom"}
	check("friends", "L'ATC ne voit que toi et tes amis", "entre vous : Viper, Tom.")
	group = false
	check("friends", "L'ATC ne voit que toi et les joueurs reliés", "Viper")
	if _, v := a.Rights.Sight(time.Now()); v.Pals != "Joueurs reliés" {
		t.Errorf("the box names %v", v.Pals)
	}
	set(&no, &yes)
	check("others", "L'ATC voit les autres avions, mais pas toi", "")
	set(&no, &no)
	check("none", "L'ATC ne voit aucun avion", "ne sépare personne")
	a.LastTac = time.Now()
	s, _ := a.Rights.Sight(time.Now())
	if s.Level != "others" || !strings.Contains(s.Note, "Tacview") {
		t.Errorf("with Tacview: %+v", s)
	}
}
