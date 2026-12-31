package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// The window in a fake DCS: opening, content, moving, click, closing.
func TestPanelLua(t *testing.T) {
	if exec.Command("lua5.1", "-e", "require 'socket'").Run() != nil {
		t.Skip("lua5.1 or LuaSocket missing")
	}
	a := newApp(t.TempDir())
	a.cfg.Source, a.cfg.RealFreq, a.cfg.UI, a.e.Slips = "dcs", false, "fr", false
	c, err := listenExport(func(m exportMsg) {
		if !a.onOverlay(m) {
			t.Error(m.K)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	out := filepath.Join(t.TempDir(), "vu")
	cmd := exec.Command("lua5.1", "testdata/dcs/fake.lua", out, "assets")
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
		var m exportMsg
		if err := json.Unmarshal([]byte(s), &m); err != nil {
			t.Fatal(err)
		}
		a.onExport(m)
	}
	get(`{"k":"o","id":"1","type":"FA-18C_hornet","pilot":"Bob","lat":41.61,"lon":41.6,"alt":600,"agl":500,"mmhg":760,"side":"Allies","tod":43200,"v":9}`)
	get(`{"k":"w","ok":true,"l":[["2","F-16C_50","Uzi 1-1",41.7,41.7,1000.0,"Allies",1,90.0],["3","Stennis","CVN-74",41.8,41.4,0.0,"Allies",3,0.0]]}`)
	get(`{"k":"b","l":[["4","Mk-82",41.61,41.61,900.0,10.0,5]]}`)
	if !a.worldOK || len(a.e.Tr.Others) != 1 || len(a.e.Tr.Ships) != 1 || len(a.fire.shots) != 1 {
		t.Errorf("DCS objects lost: allowed %t, %d aircraft, %d ship, %d weapon", a.worldOK, len(a.e.Tr.Others), len(a.e.Tr.Ships), len(a.fire.shots))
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
		o := &Track{}
		o.Ground = !air
		a.e.Tr.Own = o
		for _, ph := range []string{phNew, phStart, phTaxi, phHold, phLineup, phRollout, phInbound, phPattern, phEnroute} {
			p.Phase = ph
			l := a.panelAsks(p)
			if len(l) > panelButtons-2 {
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
		fr := p.Callsign + ", " + panelFr[s]
		q := parse(p.Callsign+", "+s, p.accepted(), nil, a.e.F)
		f := parse(fromFrench(fr), p.accepted(), nil, a.e.F)
		t.Log(s, "|", q.Intent, q.Score, "|", fr, "|", f.Intent)
		if q.Intent == "" || q.Score < sureScore || f.Intent != q.Intent {
			t.Errorf("%q: %q %.2f, French %q", s, q.Intent, q.Score, f.Intent)
		}
	}
}

func TestStartPath(t *testing.T) {
	f := filepath.Join(t.TempDir(), "start.txt")
	for p, ok := range map[string]bool{
		`C:\Users\bob\Desktop\DCS\Ogma\Ogma.exe`: true, `D:\Mes jeux (1)\Ogma.exe`: true, `C:\Users\RMI~1\Ogma.exe`: true,
		`C:\Users\Rémi\Ogma.exe`: false, `C:\a" & calc\Ogma.exe`: false, `C:\%TEMP%\Ogma.exe`: false, `\\serveur\Ogma.exe`: false, `C:\Ogma.bat`: false,
	} {
		if err := writeStartPath(f, p); (err == nil) != ok {
			t.Errorf("%s : %v", p, err)
		}
		if _, err := os.Stat(f); (err == nil) != ok {
			t.Errorf("%s: file", p)
		}
	}
}

// Ogma still starts with DCS if its script could not be updated: the file keeps the
// name that script reads.
func TestStartFileOldHook(t *testing.T) {
	d := t.TempDir()
	for _, f := range []string{hookFile(d), startFile(d)} {
		os.MkdirAll(filepath.Dir(f), 0o755)
	}
	if f, _ := startFiles(d); f != startFile(d) {
		t.Error("no script yet:", f)
	}
	os.WriteFile(hookFile(d), []byte(`io.open("demarrer.txt")`), 0o644)
	if f, other := startFiles(d); f != oldStartFile(d) || other != startFile(d) {
		t.Error("old script:", f, other)
	}
	os.WriteFile(hookFile(d), hookLua, 0o644)
	if f, other := startFiles(d); f != startFile(d) || other != oldStartFile(d) {
		t.Error("current script:", f, other)
	}
	os.WriteFile(startFile(d), nil, 0o644)
	os.WriteFile(oldStartFile(d), nil, 0o644)
	if err := writeStart(d, false); err != nil || exists(startFile(d)) || exists(oldStartFile(d)) {
		t.Error("start file left after unticking:", err)
	}
}
