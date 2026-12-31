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
	a.cfg.Source, a.cfg.RealFreq, a.cfg.UI, a.e.Slips = "dcs", false, "fr", false
	c, err := dcs.ListenExport(func(m dcs.ExportMsg) {
		if !a.onOverlay(m) {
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
			a.mu.Lock()
			a.panelTick(time.Now())
			a.mu.Unlock()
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
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.panel.X != 1472 || a.panel.Y != 0 {
		t.Errorf("%+v", a.panel)
	}
	if !slices.ContainsFunc(a.log, func(e entry) bool { return e.Who == "moi" && strings.Contains(e.Text, "say altimeter") }) {
		t.Errorf("click lost: %+v", a.log)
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
		a.onExport(m)
	}
	get(`{"k":"o","id":"1","type":"FA-18C_hornet","pilot":"Bob","lat":41.61,"lon":41.6,"alt":600,"agl":500,"mmhg":760,"side":"Allies","tod":43200,"v":9}`)
	get(`{"k":"w","ok":true,"l":[["2","F-16C_50","Uzi 1-1",41.7,41.7,1000.0,"Allies",1,90.0],["3","Stennis","CVN-74",41.8,41.4,0.0,"Allies",3,0.0]]}`)
	get(`{"k":"b","l":[["4","Mk-82",41.61,41.61,900.0,10.0,5]]}`)
	if !a.worldOK || len(a.e.Tr.Others) != 1 || len(a.e.Tr.Ships) != 1 || len(a.fire.Shots) != 1 {
		t.Errorf("DCS objects lost: allowed %t, %d aircraft, %d ship, %d weapon", a.worldOK, len(a.e.Tr.Others), len(a.e.Tr.Ships), len(a.fire.Shots))
	}
	get(`{"k":"w","ok":true}`) // the window opens: nothing to do with the server's permissions
	get(`{"k":"b","id":"say","text":"say altimeter"}`)
	if !slices.ContainsFunc(a.log, func(e entry) bool { return e.Who == "moi" && strings.Contains(e.Text, "say altimeter") }) {
		t.Errorf("click lost: %+v", a.log)
	}
	get(`{"k":"w","ok":false,"l":[]}`) // the server hides the other aircraft
	if a.worldOK {
		t.Error("server refusal ignored")
	}
}

// Every request offered by a button must be understood, in both languages.
func TestPanelAsks(t *testing.T) {
	a := newApp(t.TempDir())
	p := a.own()
	seen := map[string]bool{}
	for _, air := range []bool{false, true} {
		o := &traffic.Track{}
		o.Ground = !air
		a.e.Tr.Own = o
		for _, ph := range []string{model.PhNew, model.PhStart, model.PhTaxi, model.PhHold, model.PhLineup, model.PhRollout, model.PhInbound, model.PhPattern, model.PhEnroute} {
			p.Phase = ph
			l := a.panelAsks(p)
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
		q := nlu.Parse(p.Callsign+", "+s, p.Accepted(), nil, a.e.F)
		f := nlu.Parse(french.FromFrench(fr), p.Accepted(), nil, a.e.F)
		t.Log(s, "|", q.Intent, q.Score, "|", fr, "|", f.Intent)
		if q.Intent == "" || q.Score < nlu.SureScore || f.Intent != q.Intent {
			t.Errorf("%q: %q %.2f, French %q", s, q.Intent, q.Score, f.Intent)
		}
	}
}
