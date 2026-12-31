package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// withLessons isolates the learned table.
func withLessons(t *testing.T) *App {
	old := learned
	learned = &lessons{mine: map[string]*lesson{}, common: map[string]string{}, own: true, shared: true}
	t.Cleanup(func() { learned = old })
	return &App{dir: t.TempDir(), cfg: Config{Learn: true, Common: true}, e: newEngine(batumi)}
}

func downwindPilot(e *Engine) *Pilot {
	p := e.Pilot("own", "Colt 1-1")
	p.Phase, p.Svc, p.contacted, p.greeted = phPattern, svcTower, true, true
	return p
}

func TestLearnRephrase(t *testing.T) {
	a := withLessons(t)
	e := a.e
	var out []string
	e.Out = func(_ *Pilot, s string) { out = append(out, s) }
	e.Teach = a.taughtBy
	bad := "Colt 1-1, zorglub runway 13"
	for i, want := range []string{"", "confirm downwind"} {
		p := downwindPilot(e)
		out = nil
		q := e.Hear(p, bad)
		if i == 0 && q.Score >= sureScore {
			t.Fatal("already understood")
		}
		if want != "" && !strings.Contains(strings.Join(out, "\n"), want) {
			t.Fatalf("%q without %q", out, want)
		}
		if i == 0 {
			e.Hear(p, "Colt 1-1, downwind runway 13")
		} else {
			e.Hear(p, "affirm")
		}
	}
	if q := e.Hear(downwindPilot(e), bad); !q.Learned || q.Intent != "downwind" || q.Score < sureScore {
		t.Fatalf("not learned: %+v", q)
	}
	// File read back at the next startup.
	learned.mine = map[string]*lesson{}
	a.startLessons()
	if in, sure := learned.find("", "zorglub runway 31"); in != "downwind" || !sure {
		t.Fatal(in, sure)
	}
	// "negative" right after: forgotten.
	p := downwindPilot(e)
	e.Hear(p, bad)
	e.Hear(p, "negative")
	e.Hear(p, bad)
	p.confirm = nil
	if _, sure := learned.find("", "zorglub"); sure {
		t.Fatal("still sure after two refusals")
	}
}

func TestLearnSafety(t *testing.T) {
	a := withLessons(t)
	for _, x := range [][2]string{{"zorglub", "mayday"}, {"13 at 500", "downwind"}, {"fuck off", "landing"}, {"zorglub", "nawak"}, {"point_kobuleti", "inbound"}} {
		if learned.teach("", x[0], x[1], "", "en", 2) {
			t.Error("learned:", x)
		}
	}
	if learned.teach(svcRange, "zorglub", "inhot", "", "en", 2) || learned.teach(svcJtac, "zorglub", "nineline", "", "en", 2) {
		t.Error("weapons request learned")
	}
	learned.teach("", "zorglub", "downwind", "", "en", 2)
	learned.teach("", "zorglub", "base", "", "en", 2)
	if in, _ := learned.find("", "zorglub"); in != "" {
		t.Error("two meanings and one answer:", in)
	}
	if q := parse("Colt 1-1, on final runway 13", "Colt 1-1", nil, batumi); q.Intent != "final" || q.Learned {
		t.Error("a known phrase must not go through learning")
	}
	a.cfg.Learn = false
	a.taughtBy(&Pilot{}, "", "abcdef", "base", 2)
	if learned.mine["abcdef"] != nil {
		t.Error("learned despite the setting")
	}
}

func TestLearnSend(t *testing.T) {
	a := withLessons(t)
	a.cfg.Pilot = "Gribouille"
	learned.teach("", "zorglub runway 13", "downwind", phPattern, "", 2)
	learned.teach("", "gribouille zorg", "base", phPattern, "", 2)
	learned.teach("", "plouf", "base", phPattern, "", 1)
	v := a.lessonsView()
	if !strings.Contains(v.Body, "zorglub => downwind ; zorglub runway # ; x2 ; en") || strings.Contains(v.Body, "ribouille") || strings.Contains(v.Body, "plouf") {
		t.Fatal(v.Body)
	}
	if !strings.HasPrefix(v.URL, "https://github.com/") || !strings.Contains(v.URL, "zorglub") {
		t.Fatal(v.URL)
	}
	a.lessonsSent(false)
	if a.lessonsView().Body != "" {
		t.Error("offered twice")
	}
	a.lessonsSent(true)
	if a.lessonsView().Body == "" {
		t.Error("not put back to be sent")
	}
	a.forgetLesson("")
	if b, _ := os.ReadFile(filepath.Join(a.dir, "apprentissage.json")); strings.Contains(string(b), "zorglub") {
		t.Error("not forgotten")
	}
}

// Every line of the shared list must be valid, and must not contradict what Ogma
// already understands.
func TestCommonPhrases(t *testing.T) {
	withLessons(t)
	if err := learned.setCommon(commonJSON); err != nil {
		t.Fatal(err)
	}
	var j commonList
	mustJSON(t, commonJSON, &j)
	for k, in := range j.Phrases {
		if learned.common[k] != in {
			t.Errorf("%q => %s: line rejected", k, in)
		}
		if strings.Contains(k, "|") {
			continue
		}
		if q := parseText(k, "", nil, batumi); q.Score >= sureScore && q.Intent != in {
			t.Errorf("%q => %s: already understood as %s", k, in, q.Intent)
		}
		if q := parse("Colt 1-1, "+k, "Colt 1-1", nil, batumi); q.Intent != in {
			t.Errorf("%q => %s: gives %s", k, in, q.Intent)
		}
	}
	for _, bad := range []string{`{}`, `x`, `{"version":0}`} {
		if learned.setCommon([]byte(bad)) == nil {
			t.Error("accepted:", bad)
		}
	}
}

func mustJSON(t *testing.T, b []byte, v any) {
	t.Helper()
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatal(err)
	}
}
