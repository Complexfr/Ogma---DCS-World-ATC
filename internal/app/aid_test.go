package app

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"ogma/internal/adapter/llm"
	"ogma/internal/app/core"
	"ogma/internal/app/logs"
	"ogma/internal/app/radio"
	"ogma/internal/config"
	"ogma/internal/domain/analysis"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

const unclear = "Batumi Ground, Colt 1-1, could we proceed towards the threshold"

// thinker is a language model that answers when the test says so.
type thinker struct {
	got    chan llm.Question
	answer chan string
	err    error
}

// journal keeps what Ogma writes in its log during a test.
type journal struct {
	mu sync.Mutex
	strings.Builder
}

func (j *journal) Write(b []byte) (int, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.Builder.Write(b)
}

func (j *journal) has(part string) bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return strings.Contains(j.String(), part)
}

func newJournal(t *testing.T) *journal {
	j, old := &journal{}, log.Writer()
	log.SetOutput(j)
	t.Cleanup(func() { log.SetOutput(old) })
	return j
}

func (x *thinker) Choose(ctx context.Context, q llm.Question) (string, error) {
	x.got <- q
	select {
	case in := <-x.answer:
		return in, x.err
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

// unlearned forgets the phrases learned, which all the tests share, before and after a test.
func unlearned(t *testing.T) {
	old := nlu.Learned
	nlu.Learned = &nlu.Lessons{Mine: map[string]*nlu.Lesson{}, Common: map[string]string{}, Own: true}
	t.Cleanup(func() { nlu.Learned = old })
}

// aided is an Ogma in flight, with the option on.
func aided(t *testing.T) (*App, *thinker) {
	unlearned(t)
	a, _, _, _ := inFlight(t)
	t.Cleanup(func() { a.Life.End(time.Second) }) // nothing of this test reads the settings of the next one
	lat, lon := geo.Batumi.Geo(geo.Batumi.Parking)
	a.E.Tr.Own = nil
	a.E.Tr.SetOwn(traffic.Obs{ID: "7", Pilot: "Zorglub", Type: "F-16C_50", Lat: lat, Lon: lon, AltM: geo.Batumi.ElevFt * geo.Ft}, time.Now())
	x := &thinker{got: make(chan llm.Question, 100), answer: make(chan string, 100)}
	a.Aid.Make = func(core.Config, string) (core.Interpreter, error) { return x, nil }
	a.Under(func() { a.Syn, a.Cfg.Aid = nil, true; a.Aid.Connect() })
	return a, x
}

// ATC stays silent while the model thinks, then has its proposal confirmed.
func TestAid(t *testing.T) {
	a, x := aided(t)
	a.Voices.Hear(unclear, "")
	q := <-x.got
	if s := a.lastOf("atc"); s != "" {
		t.Errorf("ATC did not wait: %q", s)
	}
	if q.Text != unclear || q.Station != station.Ground || !q.Ground || !slices.ContainsFunc(q.Choices, func(c llm.Choice) bool { return c.ID == "taxi" && c.Means == "taxi" && len(c.Examples) > 0 }) {
		t.Errorf("sent %+v", q)
	}
	x.answer <- "taxi"
	soon(t, "ATC asks to confirm", func() bool { return strings.Contains(a.lastOf("atc"), "confirm taxi") })
	a.Voices.Hear("affirm", "")
	if s := a.lastOf("atc"); !strings.Contains(s, "holding point") {
		t.Errorf("after affirm: %q", s)
	}
}

// Without an answer, ATC asks its usual question, and the window says once what is wrong.
func TestAidFails(t *testing.T) {
	a, x := aided(t)
	x.err = &llm.Failure{Why: "key"}
	for range 2 {
		a.Voices.Hear(unclear, "")
		<-x.got
		before := core.Locked(a.State, func() int { return a.Own().Msgs })
		x.answer <- ""
		soon(t, "ATC asks as usual", func() bool { return core.Locked(a.State, func() bool { return a.Own().Msgs > before }) })
	}
	n := 0
	for _, e := range core.Locked(a.State, func() []core.Entry { return a.Log }) {
		if strings.Contains(e.Text, "Aide IA : le service refuse la clé.") {
			n++
		}
	}
	if s := a.lastOf("atc"); strings.Contains(s, "confirm taxi") || n != 1 {
		t.Errorf("ATC said %q, the window said it %d times", s, n)
	}
}

// Too slow: ATC does not wait longer than the settings say.
func TestAidSlow(t *testing.T) {
	wait := config.Aid.Wait
	config.Aid.Wait = 30 * time.Millisecond
	t.Cleanup(func() { config.Aid.Wait = wait })
	a, _ := aided(t)
	a.Voices.Hear(unclear, "")
	soon(t, "ATC asks as usual", func() bool { return a.lastOf("atc") != "" })
}

// An answer that comes after the pilot has moved on is dropped.
func TestAidLate(t *testing.T) {
	for name, change := range map[string]func(a *App){
		"the key is held":   func(a *App) { a.Talking = true },
		"another press":     func(a *App) { a.Last.Press = time.Now().Add(time.Second) },
		"a new session":     func(a *App) { a.Settings.Reset() },
		"a person controls": func(a *App) { a.Control.ControlCmd(`{"do":"hold","svc":"ground","on":true}`) },
	} {
		a, x := aided(t)
		j := newJournal(t)
		a.Voices.Hear(unclear, "")
		<-x.got
		a.Under(func() { change(a) })
		x.answer <- "taxi"
		soon(t, name+": the answer is dropped", func() bool { return j.has("aid: dropped") })
		if s := a.lastOf("atc"); s != "" {
			t.Errorf("%s: ATC said %q", name, s)
		}
	}
}

// Once the help is turned off, or the service changed, the answer of the old one does not count: ATC asks by
// itself. Another setting changes nothing.
func TestAidTurnedOff(t *testing.T) {
	for name, c := range map[string]struct {
		change  func(a *App)
		counted bool
	}{
		"turned off":      {change: func(a *App) { a.Cfg.Aid = false }},
		"another service": {change: func(a *App) { a.Cfg.AidVia, a.Cfg.AidURL = radio.AidCustom, "http://127.0.0.1:1/v1" }},
		"off and on":      {change: func(a *App) { a.Cfg.Aid = false; a.Aid.Connect(); a.Cfg.Aid = true }},
		"another setting": {change: func(a *App) { a.Cfg.Volume = 0.5 }, counted: true},
	} {
		a, x := aided(t)
		a.Voices.Hear(unclear, "")
		<-x.got
		a.Under(func() { c.change(a); a.Aid.Connect() })
		if c.counted {
			x.answer <- "taxi"
		} // else the question is stopped at once
		soon(t, "ATC asks", func() bool { return a.lastOf("atc") != "" })
		if s := a.lastOf("atc"); strings.Contains(s, "confirm taxi") != c.counted {
			t.Errorf("%s: ATC said %q", name, s)
		}
	}
}

// Nothing is sent when it must not be.
func TestAidQuiet(t *testing.T) {
	for name, set := range map[string]func(a *App){
		"option off":      func(a *App) { a.Cfg.Aid = false; a.Aid.Connect() },
		"copilot":         func(a *App) { a.Crew.Duty.Quiet = true },
		"another Ogma":    func(a *App) { a.Mode = func() (bool, bool, bool) { return true, false, true } },
		"Ogma is closing": func(a *App) { a.Life.Stop() },
	} {
		a, x := aided(t)
		a.Under(func() { set(a); a.E.Hear(a.Own(), unclear) })
		if len(x.got) != 0 {
			t.Errorf("%s: the message is sent", name)
		}
	}
	a, x := aided(t)
	for range config.Aid.PerHour + 3 {
		a.Under(func() { a.E.Hear(a.Own(), unclear) })
	}
	soon(t, "the last question is sent", func() bool { return len(x.got) == config.Aid.PerHour })
}

// The key is kept encrypted, for one service only, and never shown again.
func TestAidKey(t *testing.T) {
	const key = "sk-test-zorglub-123456"
	a := newApp(t.TempDir())
	t.Setenv("OGMA_AI_KEY", "")
	w := window{a.routes()}
	cmd := func(body string) string {
		t.Helper()
		_, why := w.post(t, "/api/cmd", body)
		return why
	}
	if why := cmd(`{"cmd":"config","config":{"aid":true}}`); why != "" || a.Aid.View().Key || a.Aid.View().Why != "clé absente" {
		t.Errorf("%q, %+v", why, a.Aid.View())
	}
	if why := cmd(`{"cmd":"aid-key","arg":"two words"}`); why == "" {
		t.Error("a strange key is accepted")
	}
	why := cmd(`{"cmd":"aid-key","arg":"` + key + `"}`)
	if runtime.GOOS != "windows" {
		if !strings.Contains(why, "OGMA_AI_KEY") || a.Aid.View().Key {
			t.Errorf("without protection: %q", why)
		}
		return
	}
	if why != "" || !a.Aid.View().Key || a.Aid.View().Why != "" {
		t.Errorf("%q, %+v", why, a.Aid.View())
	}
	a.Under(a.Save)
	shown := w.ask("GET", "/api/setup", "", "").Body.String() + w.ask("GET", "/api/state", "", "").Body.String()
	l, _ := filepath.Glob(filepath.Join(a.Dir, "*"))
	for _, f := range l {
		b, _ := os.ReadFile(f)
		shown += string(b)
	}
	if strings.Contains(shown, key) {
		t.Error("the key is shown, or kept as it is")
	}
	if os.WriteFile(filepath.Join(a.Dir, "ogma.log"), []byte("2026/12/28 01:52:58 aid: "+key+"\n"), 0o644); strings.Contains(a.Reports.ReportText(), key) {
		t.Error("the key is in the report")
	}
	if b := newApp(a.Dir); !b.Aid.View().Key {
		t.Error("the key is lost at the next start")
	}
	if cmd(`{"cmd":"config","config":{"aidVia":"custom","aidUrl":"https://example.com/v1","aidModel":"x"}}`); a.Aid.View().Key {
		t.Error("the key is given to another service")
	}
	if cmd(`{"cmd":"config","config":{"aidUrl":"http://example.com/v1"}}`); !strings.Contains(a.Aid.View().Why, "https") || cmd(`{"cmd":"aid-key","arg":"x"}`) == "" {
		t.Errorf("an address without encryption: %+v", a.Aid.View())
	}
	if cmd(`{"cmd":"config","config":{"aidUrl":"http://127.0.0.1:11434/v1"}}`); a.Aid.View().Why != "" || !a.Aid.View().Here {
		t.Errorf("a model on this PC: %+v", a.Aid.View())
	}
	cmd(`{"cmd":"config","config":{"aidVia":"anthropic"}}`)
	if cmd(`{"cmd":"aid-key","arg":""}`); a.Aid.View().Key || newApp(a.Dir).Aid.View().Key {
		t.Error("the key is not forgotten")
	}
}

// The key of the variable goes to Anthropic only, and is removed from the reports like the other one.
func TestAidKeyVariable(t *testing.T) {
	const key = "sk-test-gloubi-654321"
	t.Setenv("OGMA_AI_KEY", key)
	a := newApp(t.TempDir())
	var given string
	a.Aid.Make = func(_ core.Config, k string) (core.Interpreter, error) { given = k; return &thinker{}, nil }
	for _, c := range []struct{ via, url, want string }{
		{via: radio.AidAnthropic, want: key},
		{via: radio.AidCustom, url: "https://example.com/v1"},
		{via: radio.AidCustom, url: "http://127.0.0.1:11434/v1"},
		{via: radio.AidCustom, url: "http://example.com/v1"},
	} {
		a.Under(func() {
			a.Cfg.Aid, a.Cfg.AidVia, a.Cfg.AidURL = true, c.via, c.url
			a.Aid.Connect()
			if given != c.want || a.Aid.View().Key != (c.want != "") {
				t.Errorf("%s %s: key %q, %+v", c.via, c.url, given, a.Aid.View())
			}
		})
	}
	os.WriteFile(filepath.Join(a.Dir, "ogma.log"), []byte("2026/12/28 01:52:58 aid: "+key+"\n"), 0o644)
	if s := a.Reports.ReportText(); strings.Contains(s, key) || !strings.Contains(s, "aid: ") {
		t.Error("the key is in the report, or its line is not")
	}
}

// The copilot never accepts a proposal for the pilot.
func TestAidCopilot(t *testing.T) {
	for _, mode := range []string{radio.CopRead, radio.CopAll} {
		a, x := aided(t)
		a.Voices.Hear(unclear, "")
		<-x.got
		x.answer <- "taxi"
		soon(t, "ATC asks to confirm", func() bool { return strings.Contains(a.lastOf("atc"), "confirm taxi") })
		a.Under(func() {
			a.Cfg.Copilot = mode
			for len(a.Speech) > 0 {
				<-a.Speech
			}
			for i := range 30 {
				a.Crew.CopilotTick(time.Now().Add(time.Duration(i) * time.Second))
			}
			if a.Own().Confirm == nil {
				t.Errorf("%s: the copilot answered", mode)
			}
		})
	}
}

// Nor does it when the pilot asks it to, nor another player on board.
func TestAidSomebodyElse(t *testing.T) {
	for _, say := range []string{"copilot, affirm", "copilot, confirm runway", "copilot, tell them affirm"} {
		a, x := aided(t)
		a.Voices.Hear(unclear, "")
		<-x.got
		x.answer <- "taxi"
		soon(t, "ATC asks to confirm", func() bool { return strings.Contains(a.lastOf("atc"), "confirm taxi") })
		a.Voices.Hear(say, "")
		if s := a.lastOf("atc"); strings.Contains(s, "holding point") {
			t.Errorf("%q: ATC said %q", say, s)
		}
		a.Voices.Hear("affirm", "")
		if s := a.lastOf("atc"); say != "copilot, confirm runway" && !strings.Contains(s, "holding point") {
			t.Errorf("%q, then affirm: ATC said %q", say, s)
		}
	}
}

// A yes said before the question is heard answers something else.
func TestAidUnheard(t *testing.T) {
	a, x := aided(t)
	a.Under(func() { a.Syn = &spokenBy{} })
	a.Voices.Hear(unclear, "")
	<-x.got
	x.answer <- "taxi"
	soon(t, "ATC asks to confirm", func() bool { return strings.Contains(a.lastOf("atc"), "confirm taxi") })
	a.Voices.Hear("affirm", "")
	if s := a.lastOf("atc"); strings.Contains(s, "holding point") {
		t.Errorf("before the question: %q", s)
	}
	began := time.Now()
	a.Life.Go(a.Voices.SpeakLoop)
	heard := func() bool {
		return core.Locked(a.State, func() bool {
			x := a.Own().Airs
			return len(x) > 0 && x[len(x)-1].Nth == a.Own().Msgs && !x[len(x)-1].To.IsZero()
		})
	}
	soon(t, "the question is heard", heard)
	a.Voices.HearVoice("affirm", "", nil, false, &analysis.VoiceMeta{At: began.Add(-time.Second)})
	if s := a.lastOf("atc"); strings.Contains(s, "holding point") {
		t.Errorf("transcribed late: %q", s)
	}
	soon(t, "ATC asks again", heard)
	a.Voices.HearVoice("affirm", "", nil, false, &analysis.VoiceMeta{At: time.Now()})
	if s := a.lastOf("atc"); !strings.Contains(s, "holding point") {
		t.Errorf("after the question: %q", s)
	}
}

// The copilot reads back again once the proposal is over.
func TestAidCopilotAfter(t *testing.T) {
	a, x := aided(t)
	a.Voices.Hear(unclear, "")
	<-x.got
	x.answer <- "taxi"
	soon(t, "ATC asks to confirm", func() bool { return strings.Contains(a.lastOf("atc"), "confirm taxi") })
	a.Under(func() {
		a.Cfg.Copilot = radio.CopRead
		a.E.Say(a.Own(), "hold", "31", "hold short of runway 31")
		for len(a.Speech) > 0 {
			<-a.Speech
		}
		for i := range 30 {
			a.Crew.CopilotTick(time.Now().Add(time.Duration(i) * time.Second))
		}
	})
	if s := a.lastOf("moi"); !strings.Contains(s, "31") {
		t.Errorf("the copilot said %q", s)
	}
}

func TestMakeInterpreter(t *testing.T) {
	c := core.Config{AidVia: radio.AidCustom, AidURL: "http://127.0.0.1:1/v1"}
	if _, err := radio.MakeInterpreter(c, ""); llm.WhyOf(err) != "model" {
		t.Errorf("without a model: %v", err)
	}
	c.AidModel = "x"
	if m, err := radio.MakeInterpreter(c, ""); err != nil || m.(*llm.Compatible).Model != "x" {
		t.Errorf("a model on this PC: %v", err)
	}
	if m, err := radio.MakeInterpreter(core.Config{}, "k"); err != nil || m.(*llm.Anthropic).Key != "k" {
		t.Errorf("Anthropic: %v", err)
	}
}

// The replay gives the engine what was proposed in flight, without asking again.
func TestAidReplay(t *testing.T) {
	unlearned(t)
	hz := geo.Batumi.Freqs(station.Ground)[:1]
	env := &logs.RecEnv{V: "0.0.1", Map: geo.Batumi.Map, Field: geo.Batumi.Name, Call: "Colt 1-1", Lock: true}
	flight := func(ai ...logs.RecEvent) []logs.RecEvent {
		l := []logs.RecEvent{{K: "env", Env: env}, {K: "o", T: 1, ID: "1", Type: "F-16C_50", P: []float64{geo.Batumi.Lat, geo.Batumi.Lon, 10, 1}}, {K: "m", T: 2, Text: unclear, F: hz, On: true}}
		l = append(l, ai...)
		return append(l, logs.RecEvent{K: "m", T: 20, Text: "Colt 1-1, radio check", F: hz, On: true})
	}
	for name, c := range map[string]struct {
		ai   []logs.RecEvent
		want string
	}{
		"proposed": {ai: []logs.RecEvent{{K: "ai", T: 4.5, Text: "taxi", On: true}}, want: "confirm taxi"},
		"nothing":  {ai: []logs.RecEvent{{K: "ai", T: 4.5, On: true}}, want: "say "},
		"dropped":  {ai: []logs.RecEvent{{K: "ai", T: 4.5, Text: "taxi"}}},
		"never":    {want: "say "},
	} {
		got := strings.Join(logs.Rerun(flight(c.ai...)).Msgs[0].Got, " ")
		if !strings.Contains(got, c.want) || (got == "") != (c.want == "") {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	// The pilot spoke again before the answer: it is dropped, and still tells that ATC waited.
	l := flight(logs.RecEvent{K: "m", T: 3, Text: "Colt 1-1, radio check", F: hz, On: true, N: 2}, logs.RecEvent{K: "ai", T: 4.5, Text: "taxi", N: 1})
	l[2].N = 1
	if m := logs.Rerun(l).Msgs; len(m[0].Got) != 0 || len(m[1].Got) != 1 {
		t.Errorf("interrupted: %+v", m)
	}
	r := logs.Flown(flight(logs.RecEvent{K: "ai", T: 4.5, Text: "taxi", On: true}, logs.RecEvent{K: "r", T: 4.6, Text: "confirm taxi"}))
	if len(r.Msgs[0].Got) != 1 || len(r.Auto) != 0 {
		t.Errorf("the answer is not tied to its message: %+v", r)
	}
}

// What the pilot confirmed in flight is confirmed again in the replay, unless they had begun before the question.
func TestReplayYes(t *testing.T) {
	unlearned(t)
	hz := geo.Batumi.Freqs(station.Ground)[:1]
	lat, lon := geo.Batumi.Geo(geo.Batumi.Parking)
	env := &logs.RecEnv{V: "0.0.1", Map: geo.Batumi.Map, Field: geo.Batumi.Name, Call: "Colt 1-1", Lock: true}
	for name, c := range map[string]struct {
		yes  logs.RecEvent
		want string
	}{
		"older":      {yes: logs.RecEvent{Text: "affirm"}, want: "holding point"},
		"after":      {yes: logs.RecEvent{Text: "affirm", Ago: 1.2}, want: "holding point"},
		"before":     {yes: logs.RecEvent{Text: "affirm", Ago: 9}, want: "confirm taxi"},
		"read":       {yes: logs.RecEvent{Text: "sounds great", Ago: 1, Read: &logs.RecRead{Act: nlu.Answer, Sure: true}}, want: "holding point"},
		"read as no": {yes: logs.RecEvent{Text: "sounds great", Ago: 1, Read: &logs.RecRead{Act: nlu.Refusal, Sure: true}}, want: "say your request"},
		"not a yes":  {yes: logs.RecEvent{Text: "sounds great", Ago: 1}, want: "confirm taxi"},
	} {
		c.yes.K, c.yes.T, c.yes.F, c.yes.On = "m", 10, hz, true
		l := []logs.RecEvent{{K: "env", Env: env}, {K: "o", T: 1, ID: "1", Type: "F-16C_50", P: []float64{lat, lon, 10, 1}}, {K: "m", T: 2, Text: unclear, F: hz, On: true}, {K: "ai", T: 4.5, Text: "taxi", On: true}, c.yes}
		if m := logs.Rerun(l).Msgs; len(m) != 2 || !strings.Contains(strings.Join(m[1].Got, " "), c.want) {
			t.Errorf("%s: %+v, want %q", name, m, c.want)
		}
	}
}
