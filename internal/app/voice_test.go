package app

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/adapter/desktop"
	"ogma/internal/adapter/voice"
	"ogma/internal/app/core"
	"ogma/internal/app/voices"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/traffic"
)

// spokenBy keeps what the controllers and the crew say.
type spokenBy struct {
	mu     sync.Mutex
	said   []string
	french bool
}

func (s *spokenBy) Speak(text string, _ int, _ float32) ([]float32, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.said = append(s.said, text)
	return make([]float32, 160), 16000
}
func (s *spokenBy) HasFrench() bool        { return s.french }
func (s *spokenBy) AddFrench(*voice.Synth) {}
func (s *spokenBy) has(part string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.ContainsFunc(s.said, func(x string) bool { return strings.Contains(x, part) })
}

// understood is a recognition that always hears the same thing.
type understood struct {
	text string
	core.Recogniser
}

func (u *understood) Transcribe([]float32, int) string { return u.text }
func (u *understood) Raw([]float32, int) string        { return u.text }
func (u *understood) Expect([]string)                  {}
func (u *understood) Expected() string                 { return "" }

// openMic is a microphone that recorded so many seconds.
type openMic struct {
	seconds float64
	started int
	closed  bool
}

func (m *openMic) Start()          { m.started++ }
func (m *openMic) Stop() []float32 { return make([]float32, int(m.seconds*desktop.MicRate)) }
func (m *openMic) Level() float64  { return 0.1 }
func (m *openMic) Close()          { m.closed = true }

// inFlight is an Ogma with an aircraft at Batumi, that hears and speaks.
func inFlight(t *testing.T) (*App, *spokenBy, *understood, *openMic) {
	a, s, u, m := flownApp(t), &spokenBy{}, &understood{text: "Batumi Ground, Colt 1-1, radio check"}, &openMic{seconds: 2}
	a.E.Tr.SetOwn(traffic.Obs{ID: "7", Pilot: "Zorglub", Type: "F-16C_50", Lat: geo.Batumi.Lat, Lon: geo.Batumi.Lon, AltM: geo.Batumi.ElevFt * geo.Ft}, time.Now())
	a.Plane, a.Syn, a.Rec, a.Mic = "F-16C_50", s, u, m
	t.Cleanup(func() { a.Life.End(5 * time.Second) })
	return a, s, u, m
}

func (a *App) lastOf(who string) string {
	return core.Locked(a.State, func() string {
		for _, x := range slices.Backward(a.Log) {
			if x.Who == who {
				return x.Text
			}
		}
		return ""
	})
}

// The key is held, the pilot speaks, ATC answers aloud.
func TestTalk(t *testing.T) {
	a, s, u, m := inFlight(t)
	a.Life.Go(a.Voices.SpeakLoop)
	a.Cfg.KeepVoice = true
	k := voices.Keying{A: a.Voices}

	k.Set(true, 0, m, u)
	if !core.Locked(a.State, func() bool { return a.Talking }) || m.started != 1 {
		t.Fatal("the message is not recorded")
	}
	k.Set(true, 0, m, u) // still held
	k.Set(false, 0, m, u)
	soon(t, "ATC answers aloud", func() bool { return s.has("five by five") })
	if m.started != 1 || a.lastOf("moi") != u.text {
		t.Errorf("recorded %d times, %q", m.started, a.lastOf("moi"))
	}
	soon(t, "the frequency is free again", func() bool {
		return core.Locked(a.State, func() bool { return a.RxSvc == "" && (a.Voices.SoundErr != "" || runtime.GOOS == "windows") })
	})
	if l, _ := filepath.Glob(filepath.Join(a.Dir, "messages", "*.txt")); len(l) != 1 {
		t.Errorf("%d messages kept", len(l))
	}

	last := func() core.Attempt { return core.Locked(a.State, func() core.Attempt { return a.Last }) }
	u.text = " "
	k.Set(true, 0, m, u)
	k.Set(false, 0, m, u)
	soon(t, "an empty message is reported", func() bool { return last().Empty && last().Weak })
	m.seconds = 0.2
	k.Set(true, 0, m, u)
	k.Set(false, 0, m, u)
	if !last().Short {
		t.Error("a message too short is not reported")
	}
	// Cockpit radio off: nothing is recorded.
	a.Under(func() { a.Cfg.RealFreq = true })
	a.Link.OnExport(dcs.ExportMsg{K: "o", ID: "7", Type: "FA-18C_hornet", Lat: geo.Batumi.Lat, Lon: geo.Batumi.Lon, R: &[][]float64{{38, 131e6, 0}, {39, 131e6, 0}}})
	n := m.started
	k.Set(true, 1, m, u)
	k.Set(false, 1, m, u)
	if why := last().Why; m.started != n || why == "" {
		t.Errorf("recorded without anyone listening: %d, %q", m.started-n, why)
	}
}

// The end of any message makes the radio quiet again; the start of the last one asks for its readback, even
// if the pilot answered another one while it waited.
func TestSpokenTimes(t *testing.T) {
	a, _, _, _ := inFlight(t)
	p, old := a.Own(), time.Now().Add(-time.Minute)
	p.LastKind, p.Last, p.LastAt, p.Msgs, p.Replied = "vector", "turn left heading 270", old, 2, true
	a.Speech <- core.Speech{P: p, Nth: 1, Text: "older", Epoch: a.Epoch}
	a.Life.Go(a.Voices.SpeakLoop)
	soon(t, "the radio is quiet", func() bool { return core.Locked(a.State, func() bool { return p.LastAt.After(old) }) })
	if core.Locked(a.State, func() bool { return p.Due(time.Now()) }) {
		t.Error("the end of an older message asks for a readback already given")
	}
	a.Speech <- core.Speech{P: p, Nth: 2, Text: "last", Epoch: a.Epoch}
	soon(t, "the readback is due", func() bool { return core.Locked(a.State, func() bool { return p.Due(time.Now()) }) })
}

// Everything that speaks stays silent when Ogma closes, and a new session cuts what was
// left to say.
func TestSpeakOld(t *testing.T) {
	a, s, _, _ := inFlight(t)
	a.Speech <- core.Speech{Text: "from before", Epoch: a.Epoch - 1}
	a.Speech <- core.Speech{Text: "from the copilot", Who: "Copilot", By: "copilote", Epoch: a.Epoch}
	a.Speech <- core.Speech{Text: "guide phrase", Epoch: a.Epoch}
	a.Life.Go(a.Voices.SpeakLoop)
	soon(t, "the others are said", func() bool { return s.has("copilot") && s.has("guide") })
	if s.has("before") {
		t.Error("a message of the previous session is said")
	}
	if !a.Life.End(2 * time.Second) {
		t.Error("does not stop")
	}
}

func TestAtisAloud(t *testing.T) {
	a, s, _, _ := inFlight(t)
	if err := a.command([]byte(`{"cmd":"atis"}`)); err != nil {
		t.Fatal(err)
	}
	a.Life.Go(a.Recorded.AtisLoop)
	soon(t, "the ATIS is read", func() bool { return s.has("information") })
	soon(t, "a click plays it once", func() bool { return core.Locked(a.State, func() bool { return !a.Recorded.AtisAsk }) })
	if !strings.Contains(a.lastOf("atis"), "information") {
		t.Error("the text is not shown")
	}
}

// Listening to a phrase of the guide.
func TestListen(t *testing.T) {
	a := newApp(t.TempDir())
	if a.Voices.Listen("x") == nil {
		t.Error("no voice, and nothing says it")
	}
	s := &spokenBy{}
	a.Syn = s
	if a.Voices.Listen("Batumi Sol, Colt 1-1, demande roulage, bonjour") == nil {
		t.Error("French read with an English voice")
	}
	if err := a.Voices.Listen(strings.Repeat("request taxi ", 50)); err != nil {
		t.Fatal(err)
	}
	if x := <-a.Speech; len(x.Text) != 300 {
		t.Errorf("%d characters", len(x.Text))
	}
}

// The player reads the phrases of the voice test, then deletes them.
func TestCalibration(t *testing.T) {
	a, _, u, m := inFlight(t)
	do := func(cmd, arg string) error { return a.command([]byte(`{"cmd":"` + cmd + `","arg":"` + arg + `"}`)) }
	if do("calibrer", "99") == nil {
		t.Error("unknown phrase accepted")
	}
	read := func(n string) error {
		t.Helper()
		if err := do("calibrer", n); err != nil {
			t.Fatal(err)
		}
		return do("calibrer", "")
	}
	if err := read("0"); err != nil {
		t.Fatal(err)
	}
	if r := a.Calibration.Calib[0]; !r.OK || r.Heard != u.text {
		t.Errorf("%+v", r)
	}
	u.text = "something else"
	if err := read("1"); err != nil || a.Calibration.Calib[1].OK {
		t.Error(err, a.Calibration.Calib[1])
	}
	u.text = ""
	if read("2") == nil {
		t.Error("nothing heard, and nothing says it")
	}
	m.seconds = 0.1
	if read("2") == nil {
		t.Error("too short, and nothing says it")
	}
	if v := core.Locked(a.State, a.Calibration.CalibView); v["done"] != 2 || v["good"] != 1 {
		t.Errorf("%v", v)
	}
	if len(a.Calibration.CalibCases()) != 2 {
		t.Error("recordings lost")
	}
	if err := do("calibrer-regler", ""); err == nil || !strings.Contains(err.Error(), "au moins") {
		t.Error("tuned with two phrases:", err)
	}
	b := newApp(a.Dir) // Ogma starts again
	b.Calibration.LoadCalib()
	if len(b.Calibration.Calib) != 2 {
		t.Error("results lost")
	}
	if err := do("calibrer-zero", ""); err != nil {
		t.Fatal(err)
	}
	if l, _ := os.ReadDir(a.Calibration.CalibDir()); len(a.Calibration.Calib) != 0 || len(l) != 0 {
		t.Error("voice kept after the deletion:", l)
	}
	a.Under(func() { a.Mic = nil })
	if do("calibrer", "0") == nil {
		t.Error("no microphone, and nothing says it")
	}
}

// Without the models, nothing is downloaded until the player asks for it.
func TestVoicesAbsent(t *testing.T) {
	a := newApp(t.TempDir())
	a.Voices.Voices(false)
	if a.VoiceOK != "absente" || a.Busy {
		t.Error(a.VoiceOK, a.Busy)
	}
	a.Voices.Open = noMic
	if a.Voices.OpenMic(); a.Mic != nil || a.MicErr == "" {
		t.Errorf("no microphone, and nothing says it: %v, %q", a.Mic, a.MicErr)
	}
	a.Voices.Open = func(string) (core.Microphone, error) { return &openMic{}, nil }
	if a.Voices.OpenMic(); a.Mic == nil || a.MicErr != "" {
		t.Errorf("microphone back, but not used: %v, %q", a.Mic, a.MicErr)
	}
}
