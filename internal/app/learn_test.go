package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ogma/assets"
	"ogma/internal/app/core"
	"ogma/internal/config"
	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/station"
)

// withLessons isolates the learned table.
func withLessons(t *testing.T) *App {
	old := nlu.Learned
	nlu.Learned = &nlu.Lessons{Mine: map[string]*nlu.Lesson{}, Common: map[string]string{}, Own: true, Shared: true}
	t.Cleanup(func() { nlu.Learned = old })
	a := emptyApp()
	a.Dir = t.TempDir()
	a.Cfg = core.Config{Learn: true, Common: true}
	a.E = atc.New(geo.Batumi)
	return a
}

func downwindPilot(e *atc.Engine) *model.Pilot {
	p := e.Pilot("own", "Colt 1-1")
	p.Phase, p.Svc, p.Contacted, p.Greeted = model.PhPattern, station.Tower, true, true
	return p
}

func TestLearnRephrase(t *testing.T) {
	a := withLessons(t)
	e := a.E
	var out []string
	e.Out = func(p *model.Pilot, s string) {
		out = append(out, s)
		p.Airing(p.Msgs, e.Now())
		p.Aired(p.Msgs, e.Now())
	}
	e.Teach = a.Lessons.TaughtBy
	bad := "Colt 1-1, zorglub runway 13"
	for i, want := range []string{"", "confirm downwind"} {
		p := downwindPilot(e)
		out = nil
		q := e.Hear(p, bad)
		if i == 0 && q.Score >= config.Hearing.Sure {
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
	if q := e.Hear(downwindPilot(e), bad); !q.Learned || q.Intent != "downwind" || q.Score < config.Hearing.Sure {
		t.Fatalf("not learned: %+v", q)
	}
	// File read back at the next startup.
	nlu.Learned.Mine = map[string]*nlu.Lesson{}
	a.Lessons.StartLessons()
	if in, sure := nlu.Learned.Find("", "zorglub runway 31"); in != "downwind" || !sure {
		t.Fatal(in, sure)
	}
	// "negative" right after: forgotten.
	p := downwindPilot(e)
	e.Hear(p, bad)
	e.Hear(p, "negative")
	e.Hear(p, bad)
	p.Confirm = nil
	if _, sure := nlu.Learned.Find("", "zorglub"); sure {
		t.Fatal("still sure after two refusals")
	}
}

// The choice of the player is followed at the next start: nothing learned is used if they have turned it off.
func TestLearnOffAtStart(t *testing.T) {
	withLessons(t)
	dir := t.TempDir()
	a := newApp(dir)
	t.Cleanup(func() { a.Life.End(time.Second) })
	a.Cfg.Learn, a.Cfg.Common = false, true
	a.Under(a.Save)
	nlu.Learned = &nlu.Lessons{Mine: map[string]*nlu.Lesson{}, Common: map[string]string{}}
	b := newApp(dir)
	t.Cleanup(func() { b.Life.End(time.Second) })
	if b.Cfg.Learn || nlu.Learned.Own || !nlu.Learned.Shared {
		t.Errorf("learn %t, used %t, shared %t", b.Cfg.Learn, nlu.Learned.Own, nlu.Learned.Shared)
	}
}

func TestLearnSafety(t *testing.T) {
	a := withLessons(t)
	for _, x := range [][2]string{{"zorglub", "mayday"}, {"13 at 500", "downwind"}, {"fuck off", "landing"}, {"zorglub", "nawak"}, {"point_kobuleti", "inbound"}} {
		if nlu.Learned.Teach("", x[0], x[1], "", "en", 2) {
			t.Error("learned:", x)
		}
	}
	if nlu.Learned.Teach(station.Range, "zorglub", "inhot", "", "en", 2) || nlu.Learned.Teach(station.Jtac, "zorglub", "nineline", "", "en", 2) {
		t.Error("weapons request learned")
	}
	nlu.Learned.Teach("", "zorglub", "downwind", "", "en", 2)
	nlu.Learned.Teach("", "zorglub", "base", "", "en", 2)
	if in, _ := nlu.Learned.Find("", "zorglub"); in != "" {
		t.Error("two meanings and one answer:", in)
	}
	if q := nlu.Parse("Colt 1-1, on final runway 13", "Colt 1-1", nil, geo.Batumi); q.Intent != "final" || q.Learned {
		t.Error("a known phrase must not go through learning")
	}
	a.Cfg.Learn = false
	a.Lessons.TaughtBy(&model.Pilot{}, "", "abcdef", "base", 2)
	if nlu.Learned.Mine["abcdef"] != nil {
		t.Error("learned despite the setting")
	}
}

func TestLearnSend(t *testing.T) {
	a := withLessons(t)
	a.Cfg.Pilot = "Gribouille"
	nlu.Learned.Teach("", "zorglub runway 13", "downwind", model.PhPattern, "", 2)
	nlu.Learned.Teach("", "gribouille zorg", "base", model.PhPattern, "", 2)
	nlu.Learned.Teach("", "plouf", "base", model.PhPattern, "", 1)
	v := a.Lessons.LessonsView()
	if !strings.Contains(v.Body, "zorglub => downwind ; zorglub runway # ; x2 ; en") || strings.Contains(v.Body, "ribouille") || strings.Contains(v.Body, "plouf") {
		t.Fatal(v.Body)
	}
	if !strings.HasPrefix(v.URL, "https://github.com/") || !strings.Contains(v.URL, "zorglub") {
		t.Fatal(v.URL)
	}
	a.Lessons.LessonsSent(false)
	if a.Lessons.LessonsView().Body != "" {
		t.Error("offered twice")
	}
	a.Lessons.LessonsSent(true)
	if a.Lessons.LessonsView().Body == "" {
		t.Error("not put back to be sent")
	}
	a.Lessons.ForgetLesson("")
	if b, _ := os.ReadFile(filepath.Join(a.Dir, "apprentissage.json")); strings.Contains(string(b), "zorglub") {
		t.Error("not forgotten")
	}
}

// Every line of the shared list must be valid, and must not contradict what Ogma
// already understands.
func TestCommonPhrases(t *testing.T) {
	withLessons(t)
	if err := nlu.Learned.SetCommon(assets.Phrases); err != nil {
		t.Fatal(err)
	}
	var j nlu.CommonList
	mustJSON(t, assets.Phrases, &j)
	for k, in := range j.Phrases {
		if nlu.Learned.Common[k] != in {
			t.Errorf("%q => %s: line rejected", k, in)
		}
		if strings.Contains(k, "|") {
			continue
		}
		if q := nlu.ParseText(k, "", nil, geo.Batumi); q.Score >= config.Hearing.Sure && q.Intent != in {
			t.Errorf("%q => %s: already understood as %s", k, in, q.Intent)
		}
		if q := nlu.Parse("Colt 1-1, "+k, "Colt 1-1", nil, geo.Batumi); q.Intent != in {
			t.Errorf("%q => %s: gives %s", k, in, q.Intent)
		}
	}
	for _, bad := range []string{`{}`, `x`, `{"version":0}`} {
		if nlu.Learned.SetCommon([]byte(bad)) == nil {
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
