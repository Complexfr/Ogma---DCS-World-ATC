package app

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/app/core"
	"ogma/internal/config"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/french"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/traffic"
	"ogma/internal/testkit"
)

// The window in a fake DCS: opening, content, moving, click, closing.
func TestPanelLua(t *testing.T) {
	if exec.Command("lua5.1", "-e", "require 'socket'").Run() != nil {
		t.Skip("lua5.1 or LuaSocket missing")
	}
	a := newApp(t.TempDir())
	a.Cfg.Source, a.Cfg.RealFreq, a.Cfg.UI, a.E.Slips = "dcs", false, "fr", false
	c, err := dcs.ListenExport(func(m dcs.ExportMsg) {
		if !a.Link.OnOverlay(m) {
			t.Error(m.K)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	out := filepath.Join(t.TempDir(), "vu")
	cmd := exec.Command("lua5.1", testkit.Path("testdata/dcs/fake.lua"), out, testkit.Path("assets"))
	var errs strings.Builder
	cmd.Stderr = &errs
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	stop := time.After(2 * time.Second)
	for tick := time.Tick(50 * time.Millisecond); ; {
		select {
		case <-tick:
			a.Mu.Lock()
			a.Panel.PanelTick(time.Now())
			a.Mu.Unlock()
			continue
		case <-stop:
		}
		break
	}
	if err := cmd.Wait(); err != nil {
		t.Fatal(err, errs.String())
	}
	b, _ := os.ReadFile(out)
	s := string(b)
	t.Log(s)
	for _, w := range []string{"FENETRE 1432 448 true", "R  Batumi Tower", "B Say altimeter", "B Signaler un défaut", "FERMEE 10 false false"} {
		if !strings.Contains(s, w) {
			t.Errorf("%q missing", w)
		}
	}
	a.Mu.Lock()
	defer a.Mu.Unlock()
	if a.Panel.Window.X != 1472 || a.Panel.Window.Y != 0 {
		t.Errorf("%+v", a.Panel.Window)
	}
	if !slices.ContainsFunc(a.Log, func(e core.Entry) bool { return e.Who == "moi" && strings.Contains(e.Text, "say altimeter") }) {
		t.Errorf("click lost: %+v", a.Log)
	}
}

// "w" and "b" are sent by both OgmaExport.lua and the window: DCS objects go to
// the engine, opening and clicks go to the window.
func TestPanelExportKinds(t *testing.T) {
	a := newApp(t.TempDir())
	get := func(s string) {
		t.Helper()
		var m dcs.ExportMsg
		if err := json.Unmarshal([]byte(s), &m); err != nil {
			t.Fatal(err)
		}
		a.Link.OnExport(m)
	}
	get(`{"k":"o","id":"1","type":"FA-18C_hornet","pilot":"Bob","lat":41.61,"lon":41.6,"alt":600,"agl":500,"mmhg":760,"side":"Allies","tod":43200,"v":9}`)
	get(`{"k":"w","ok":true,"l":[["2","F-16C_50","Uzi 1-1",41.7,41.7,1000.0,"Allies",1,90.0],["3","Stennis","CVN-74",41.8,41.4,0.0,"Allies",3,0.0]]}`)
	get(`{"k":"b","l":[["4","Mk-82",41.61,41.61,900.0,10.0,5]]}`)
	if !a.WorldOK || len(a.E.Tr.Others) != 1 || len(a.E.Tr.Ships) != 1 || len(a.Scores.Fire.Shots) != 1 {
		t.Errorf("DCS objects lost: allowed %t, %d aircraft, %d ship, %d weapon", a.WorldOK, len(a.E.Tr.Others), len(a.E.Tr.Ships), len(a.Scores.Fire.Shots))
	}
	get(`{"k":"w","ok":true}`) // the window opens: nothing to do with the server's permissions
	get(`{"k":"b","id":"say","text":"say altimeter"}`)
	if !slices.ContainsFunc(a.Log, func(e core.Entry) bool { return e.Who == "moi" && strings.Contains(e.Text, "say altimeter") }) {
		t.Errorf("click lost: %+v", a.Log)
	}
	get(`{"k":"w","ok":false,"l":[]}`) // the server hides the other aircraft
	if a.WorldOK {
		t.Error("server refusal ignored")
	}
}

// A message that no script sends does nothing: it does not even take over from the simulator.
func TestUnknownMessage(t *testing.T) {
	a := newApp(t.TempDir())
	e, epoch := a.E, a.Epoch
	for _, k := range []string{"future", "world", "weapons", ""} {
		ok := true
		a.Link.OnExport(dcs.ExportMsg{K: k, OK: &ok, L: [][]any{}})
		if a.E != e || a.Epoch != epoch || a.DcsLive || a.WorldOK || !a.LastWorld.IsZero() || !a.Link.LastDCS.IsZero() {
			t.Errorf("%q does something", k)
		}
	}
}

// Every request offered by a button must be understood, in both languages.
func TestPanelAsks(t *testing.T) {
	a := newApp(t.TempDir())
	p := a.Own()
	seen := map[string]bool{}
	for _, air := range []bool{false, true} {
		o := &traffic.Track{}
		o.Ground = !air
		a.E.Tr.Own = o
		for _, ph := range []string{model.PhNew, model.PhStart, model.PhTaxi, model.PhHold, model.PhLineup, model.PhRollout, model.PhInbound, model.PhPattern, model.PhEnroute} {
			p.Phase = ph
			l := a.Panel.PanelAsks(p)
			if len(l) > dcs.PanelButtons-2 {
				t.Errorf("%s: %d requests", ph, len(l))
			}
			for _, s := range l {
				seen[s] = true
			}
		}
	}
	for _, s := range []string{"affirm", "negative", "standby"} {
		seen[s] = true
	}
	for s := range seen {
		fr := p.Callsign + ", " + dcs.PanelFr[s]
		q := nlu.Parse(p.Callsign+", "+s, p.Accepted(), nil, a.E.F)
		f := nlu.Parse(french.FromFrench(fr), p.Accepted(), nil, a.E.F)
		t.Log(s, "|", q.Intent, q.Score, "|", fr, "|", f.Intent)
		if q.Intent == "" || q.Score < config.Hearing.Sure || f.Intent != q.Intent {
			t.Errorf("%q: %q %.2f, French %q", s, q.Intent, q.Score, f.Intent)
		}
	}
}
