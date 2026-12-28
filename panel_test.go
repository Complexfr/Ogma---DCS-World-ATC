package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// La fenêtre dans un faux DCS : ouverture, contenu, déplacement, clic, fermeture.
func TestPanelLua(t *testing.T) {
	if exec.Command("lua5.1", "-e", "require 'socket'").Run() != nil {
		t.Skip("lua5.1 ou LuaSocket absent")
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
	cmd := exec.Command("lua5.1", "testdata/dcs/faux.lua", out, "assets")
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
			t.Errorf("%q absent", w)
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.panel.X != 1472 || a.panel.Y != 0 || a.panel.Open {
		t.Errorf("%+v", a.panel)
	}
	if !slices.ContainsFunc(a.log, func(e entry) bool { return e.Who == "moi" && strings.Contains(e.Text, "say altimeter") }) {
		t.Errorf("clic perdu : %+v", a.log)
	}
}

// Chaque demande proposée par un bouton doit être comprise, dans les deux langues.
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
				t.Errorf("%s : %d demandes", ph, len(l))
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
			t.Errorf("%q : %q %.2f, français %q", s, q.Intent, q.Score, f.Intent)
		}
	}
}

func TestStartPath(t *testing.T) {
	f := filepath.Join(t.TempDir(), "demarrer.txt")
	for p, ok := range map[string]bool{
		`C:\Users\bob\Desktop\DCS\Ogma\Ogma.exe`: true, `D:\Mes jeux (1)\Ogma.exe`: true, `C:\Users\RMI~1\Ogma.exe`: true,
		`C:\Users\Rémi\Ogma.exe`: false, `C:\a" & calc\Ogma.exe`: false, `C:\%TEMP%\Ogma.exe`: false, `\\serveur\Ogma.exe`: false, `C:\Ogma.bat`: false,
	} {
		if err := writeStartPath(f, p); (err == nil) != ok {
			t.Errorf("%s : %v", p, err)
		}
		if _, err := os.Stat(f); (err == nil) != ok {
			t.Errorf("%s : fichier", p)
		}
	}
}
