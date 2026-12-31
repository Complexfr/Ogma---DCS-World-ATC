package app

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ogma/internal/app/logs"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/traffic"
	"ogma/internal/testkit"
	"ogma/internal/testkit/simkit"
)

// What recognition writes when you say "Ogma, note that", « note ça » or "report a
// problem" (synthetic voices, v2 and v3 models).
func TestDefectHeard(t *testing.T) {
	yes := `Oma, note that.
Oldman note that.
Oh, Minota,
Old math, note this, the tower sent me to the wrong runway.
Oba, note this. The tower sent me to the wrong runway.
Old Ma, report a problem.
Aumer, report a problem.
Obuma, not sin.
Obermar, Nutsan.
Ugmar, not sir. Ilmar envoyed chor la mouse piece.
Upman notable.
Ogmat no this, the tower sent me to the wrong runway.
Oh my reporter problem.
Old Matt Reporter Problem.
OBMA, report a problem.
Au Guma, notes ça.
Odema, note.
Ughma, Motsa.
Obama, note ça.
Ogma, note ça. Il m'a renvoyé sur la mauvaise piste.
Goma. Note ça. Il mar, oui, sur la mauvaise piste.
Au gomain, note ça.
Obuma signale un défaut.
Note that.
Note ça.
Copilot, note that, wrong runway.
Aubemart signal and default.`
	miss := 0
	for _, l := range strings.Split(yes, "\n") {
		if _, ok := logs.DefectHear(l); !ok {
			miss++
			t.Log("not recognised:", l)
		}
	}
	if miss > 2 { // the two most distorted
		t.Error(miss, "missed reports")
	}
	if r, _ := logs.DefectHear("Ogma, note that, the tower sent me to runway 25."); r != "the tower sent me to runway 25." {
		t.Error("remark:", r)
	}
	for _, l := range []string{"Batumi Tower, Colt one one, not ready", "Colt 1-1, negative, not in sight", "Not in sight", "Amman Tower, not yet", "Roger, not able", "Tower, Colt one one, I have a problem", "No that's wrong", "Colt 1-1, report a problem with my gear", "Approach, note that I have information Bravo", "On final, not established", "Unable, note that I am low on fuel", "Uh, not ready"} {
		if _, ok := logs.DefectHear(l); ok {
			t.Error("mistaken for a report:", l)
		}
	}
}

// No known radio phrase may be mistaken for a report.
func TestDefectCorpus(t *testing.T) {
	l, _ := filepath.Glob(testkit.Path("testdata/*.txt"))
	n := 0
	for _, f := range l {
		b, _ := os.ReadFile(f)
		for _, x := range strings.Split(string(b), "\n") {
			for _, y := range strings.Split(x, "|") {
				n++
				if _, ok := logs.DefectHear(y); ok {
					t.Errorf("%s : %s", f, y)
				}
			}
		}
	}
	for _, x := range simkit.Corpus(t) {
		n++
		if _, ok := logs.DefectHear(x); ok {
			t.Error(x)
		}
	}
	t.Log(n, "phrases")
}

func flownApp(t *testing.T) *App {
	a := newApp(t.TempDir())
	a.Cfg.Source, a.Cfg.RealFreq, a.Cfg.Callsign = "dcs", false, "Colt 1-1"
	a.Player = "Zorglub"
	a.Settings.Apply()
	return a
}

func TestDefectReport(t *testing.T) {
	a := flownApp(t)
	put := func() {
		a.E.Tr.SetOwn(traffic.Obs{ID: "7", Pilot: "Zorglub", Type: "F-16C_50", Lat: geo.Batumi.Lat, Lon: geo.Batumi.Lon, AltM: geo.Batumi.ElevFt * geo.Ft, AGLm: 0}, time.Now())
		a.E.Tr.Put(traffic.Obs{ID: "8", Pilot: "Fantasio", Type: "Su-25", Lat: geo.Batumi.Lat + 0.01, Lon: geo.Batumi.Lon, AltM: 900, AGLm: 800}, time.Now())
		a.Plane = "F-16C_50"
	}
	put()
	a.Recorder.RecTick(time.Now())
	a.Voices.Hear("Batumi Ground, Colt 1-1, request taxi", "")
	a.Recorder.RecTick(time.Now())
	a.Voices.Hear("Ogma, note that, Zorglub at 192.168.1.4 says the runway is wrong", "")
	if len(a.Defects.List) != 1 || a.Defects.List[0].Text == "" || len(a.Defects.List[0].Lines) < 2 || a.Defects.List[0].Lines[0].Text != "Batumi Ground, Colt 1-1, request taxi" {
		t.Fatalf("%+v", a.Defects.List)
	}
	if n := a.Log[len(a.Log)-1]; n.Who != "bord" {
		t.Error("no answer:", n)
	}
	os.WriteFile(filepath.Join(a.Dir, "ogma.log"), []byte("2026/12/28 01:52:58 Ogma 1\n2026/12/28 01:52:59 models: C:\\Users\\Zorglub\\x\n2026/12/28 01:52:59 joueur : secret\n"), 0o644)
	b, name, err := a.Reports.ReportFile()
	if err != nil || !strings.HasSuffix(name, ".zip") {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, f := range z.File {
		r, _ := f.Open()
		x, _ := io.ReadAll(r)
		got[f.Name] = string(x)
		if strings.HasSuffix(f.Name, ".rec") {
			p := filepath.Join(t.TempDir(), "x")
			os.WriteFile(p, x, 0o644)
			ev, err := logs.ReadRec(p)
			if err != nil || len(ev) < 5 {
				t.Error(f.Name, err, len(ev))
			}
			for _, e := range ev {
				got[f.Name] += e.Text
				if e.Env != nil {
					got[f.Name] += strings.Join(e.Env.Names, " ") + e.Env.Call
				}
			}
		}
	}
	if len(got) != 3 {
		t.Error("files:", len(got))
	}
	for f, x := range got {
		for _, bad := range []string{"orglub", "ORGLUB", "antasio", "192.168", "secret", "Users"} {
			if strings.Contains(x, bad) {
				t.Errorf("%s contains %s", f, bad)
			}
		}
	}
	if !strings.Contains(got["report.txt"], "says the runway is wrong") || !strings.Contains(got["report.txt"], "request taxi") {
		t.Error(got["report.txt"])
	}
}
