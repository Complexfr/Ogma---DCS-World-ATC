package app

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/adapter/srs"
	"ogma/internal/app/core"
	"ogma/internal/app/voices"
	"ogma/internal/config"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
	"ogma/internal/testkit"
)

// short sets a delay of the settings for one test.
func short(t *testing.T, x *time.Duration, d time.Duration) {
	old := *x
	*x = d
	t.Cleanup(func() { *x = old })
}

// keys sets the SRS keys held: the radio selected, 0 if none, and whether they transmit. Ogma sees them at once.
func (b *bridged) keys(radio int, on bool) {
	b.Under(func() { b.Voices.Keys = func() (int, bool) { return radio, on } })
	b.do(`"do":"hello"`)
}

// sentence is what the pilot says, recorded by the other program.
type sentence struct {
	id, text string
	from, to time.Time
}

func (b *bridged) begin(id string) *sentence {
	s := &sentence{id: id, from: time.Now()}
	b.do(fmt.Sprintf(`"do":"press","id":%q,"fromMs":0`, id))
	return s
}

func (s *sentence) end(text string) *sentence { s.text, s.to = text, time.Now(); return s }

// send gives the sentence to Ogma, as late as the test wants.
func (b *bridged) send(s *sentence, more string) map[string]any {
	b.t.Helper()
	ms := func(t time.Time) float64 { return float64(time.Since(t).Microseconds()) / 1000 }
	m, why := b.do(fmt.Sprintf(`"do":"call","id":%q,"text":%q,"local":"none","fromMs":%f,"toMs":%f%s`, s.id, s.text, ms(s.from), ms(s.to), more))
	if why != "" {
		b.t.Fatalf("%q: %s", s.text, why)
	}
	return m
}

// The radio is that of the key held when the sentence began, whatever the pilot has turned since, in whatever order
// the two sentences arrive.
func TestBridgeOrders(t *testing.T) {
	short(t, &config.Bridge.KeyLag, time.Millisecond)
	for _, swapped := range []bool{false, true} {
		b := newBridged(t)
		b.keys(1, true) // 305, nobody listens
		x := b.begin("a")
		time.Sleep(5 * time.Millisecond)
		x.end("two, engage bandits")
		b.keys(-1, false)
		b.keys(2, true) // the tower
		y := b.begin("b")
		time.Sleep(5 * time.Millisecond)
		y.end("zorglub gloubi")
		b.keys(-1, false)
		b.Under(func() { b.Sets[1].MHz = 305 }) // turned before the transcription
		b.do(`"do":"hello"`)
		got := map[string]any{}
		for i, s := range []*sentence{x, y} {
			if swapped {
				s = []*sentence{y, x}[i]
			}
			got[s.id] = b.send(s, "")["by"]
		}
		if got["a"] != "none" || got["b"] != "frequency" {
			t.Errorf("swapped %t: %v", swapped, got)
		}
	}
}

// A sentence released without a transcription takes nothing from the next one, even if its release comes later.
func TestBridgeBackToBack(t *testing.T) {
	short(t, &config.Bridge.KeyLag, time.Millisecond)
	for _, late := range []bool{false, true} {
		b := newBridged(t)
		b.keys(1, true)
		b.begin("a")
		b.keys(-1, false)
		if !late {
			b.do(`"do":"release","id":"a","toMs":0`)
		}
		b.keys(2, true)
		y := b.begin("b")
		if b.do(`"do":"release","id":"a","toMs":0`); !b.Talking || b.TxRadio != 2 {
			t.Errorf("late %t: talking %t on %d", late, b.Talking, b.TxRadio)
		}
		time.Sleep(3 * time.Millisecond)
		y.end("zorglub gloubi")
		if m := b.send(y, ""); m["by"] != "frequency" || m["heard"] != true || b.Talking {
			t.Errorf("late %t: %v, talking %t", late, m, b.Talking)
		}
		if m := b.send((&sentence{id: "a", from: y.from}).end("zorglub gloubi"), ""); m["taken"] != true || m["heard"] != false || m["why"] == "" {
			t.Errorf("late %t: after its release: %v", late, m)
		}
	}
}

// A release that is lost does not hold the radio for ever, even if the other program still says hello.
func TestBridgeLostRelease(t *testing.T) {
	short(t, &config.Bridge.PressMax, 100*time.Millisecond)
	b := newBridged(t)
	b.keys(2, true)
	x := b.begin("a")
	soon(t, "the radio is free", func() bool {
		b.do(`"do":"hello"`)
		return !core.Locked(b.State, func() bool { return b.Talking })
	})
	if m := b.send(x.end("Batumi Tower, Colt 1-1, radio check"), ""); m["heard"] != true {
		t.Errorf("its message comes at last: %v", m)
	}
	b.Life.End(time.Second)
}

// The microphone of Ogma was open when the other program came: this sentence belongs to Ogma, whatever each one
// has understood, and the next one to the other program.
func TestBridgeOwnRecording(t *testing.T) {
	b := newBridged(t)
	rec, mic := &understood{text: "request taxi"}, &openMic{seconds: 2}
	k := voices.Keying{A: b.Voices}
	from := time.Now()
	k.Set(true, 0, mic, rec)
	b.do(`"do":"hello"`) // it comes in the middle of the sentence
	time.Sleep(5 * time.Millisecond)
	k.Set(false, 0, mic, rec)
	soon(t, "Ogma writes it down", func() bool { return b.lastOf("moi") == "request taxi" })
	if m := b.send((&sentence{id: "a", from: from}).end("two, engage"), ""); m["by"] != "own" || m["taken"] != true {
		t.Errorf("%v", m)
	}
	time.Sleep(5 * time.Millisecond)
	x := b.begin("b")
	k.Set(true, 0, mic, rec) // the same key
	time.Sleep(2 * time.Millisecond)
	k.Set(false, 0, mic, rec)
	if m := b.send(x.end("Batumi Tower, Colt 1-1, radio check"), ""); m["by"] != "name" || m["heard"] != true || mic.started != 1 {
		t.Errorf("%v, recorded %d times", m, mic.started)
	}
}

// A yes that began before the end of the question answers something else, however late it is transcribed.
func TestBridgeEarlyYes(t *testing.T) {
	b := newBridged(t)
	b.parked()
	b.keys(-1, false)
	early := b.begin("a")
	time.Sleep(3 * time.Millisecond)
	early.end("affirm")
	b.Voices.Hear("Batumi Ground, Colt 1-1, request taxi unless told otherwise", "")
	if s := b.lastOf("atc"); !strings.Contains(s, "confirm taxi") {
		t.Fatalf("ATC said %q", s)
	}
	if m := b.send(early, ""); m["by"] == "question" || strings.Contains(b.lastOf("atc"), "holding point") {
		t.Errorf("before the question: %v, ATC said %q", m, b.lastOf("atc"))
	}
	time.Sleep(3 * time.Millisecond)
	if m := b.send(b.begin("b").end("affirm"), ""); m["by"] != "question" || !strings.Contains(b.lastOf("atc"), "holding point") {
		t.Errorf("after the question: %v, ATC said %q", m, b.lastOf("atc"))
	}
}

// onServer is an Ogma that controls for a fake SRS server, with its player and another one there.
type onServer struct {
	*bridged
	me, other *srs.Net
	u         *understood
}

func onGround() srs.Tuning { return srs.Tuning{Hz: geo.Batumi.Freqs(station.Ground)[0] * 1e6} }

func newOnServer(t *testing.T) onServer {
	server := testkit.NewFakeSRS(t)
	a, _, u, _ := inFlight(t)
	a.Cfg.Shared, a.Cfg.SrsManual, a.Cfg.SrsAddr, a.Cfg.Bridge, a.Cfg.Pilot = true, true, server.Addr, true, "Zorglub"
	a.Under(a.Sharing.SetShared)
	a.Life.Go(a.ticks)
	t.Cleanup(func() { a.Life.End(time.Second); a.Under(a.Sharing.Leave) })
	b := &bridged{a, window{a.routes()}, t}
	b.Voices.Keys = func() (int, bool) { return -1, false }
	soon(t, "Ogma controls", func() bool { return core.Locked(a.State, func() bool { return !a.Standby() }) })
	join := func(name string, unit uint32) *srs.Net {
		n := srs.NewNet(server.Addr, func(srs.Talk) {})
		t.Cleanup(n.Close)
		n.Pose(name, 2, unit)
		n.Listen(map[int][]srs.Tuning{2: {onGround()}})
		return n
	}
	s := onServer{b, join("Zorglub", 101), join("Ace", 102), u}
	soon(t, "the players are seen on the server", func() bool {
		return core.Locked(a.State, func() bool { return len(a.Sharing.Sh.Net.Peers()) >= 2 })
	})
	return s
}

// say transmits one second of voice on the frequency of the ground, until ATC has it all.
func (s onServer) say(n *srs.Net) {
	s.t.Helper()
	done := make(chan bool)
	n.Say(2, onGround(), func() []float32 { return make([]float32, srs.Rate) }, func() {}, func() { close(done) })
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		s.t.Fatal("the message does not leave")
	}
	time.Sleep(2 * config.Srs.VoiceEnd)
}

func (s onServer) lines(text string) (n int) {
	s.Under(func() {
		for _, x := range s.Log {
			if strings.Contains(x.Text, text) {
				n++
			}
		}
	})
	return
}

// In Shared mode, the other program owns the voice of the player while it lives: the server is not listened to for
// it. The other players are still heard there, and the player again once that program is gone.
func TestBridgeSharedVoice(t *testing.T) {
	const text = "Batumi Ground, Colt 1-1, radio check"
	s := newOnServer(t)
	s.u.text = text
	s.say(s.me)
	soon(t, "the player is heard through SRS", func() bool { return s.lines(text) == 1 })
	x := s.begin("a")
	s.say(s.me)
	if m := s.send(x.end(text), ""); m["taken"] != true || m["heard"] != true || m["by"] != "name" {
		t.Errorf("from the other program: %v", m)
	}
	if n := s.lines(text); n != 2 {
		t.Errorf("the same sentence is heard %d times", n-1)
	}
	s.do(`"do":"hello"`)
	s.u.text = "Batumi Ground, Ace, request taxi"
	s.say(s.other)
	soon(t, "the other player is heard", func() bool { return s.lines("Ace, request taxi") == 1 })
	s.Under(func() { s.Lease = core.Lease{} })
	s.u.text = text
	s.say(s.me)
	soon(t, "the player is heard through SRS again", func() bool { return s.lines(text) == 3 })
}

// Another Ogma controls, and hears the player through SRS: nothing of what it hears is left to the other program.
func TestBridgeStandby(t *testing.T) {
	for _, c := range []struct {
		name, text, local string
		radio             int
		blind             bool // the radios cannot be read
		taken, heard      bool
		why               string
	}{
		{name: "on the frequency", text: "zorglub gloubi", local: "none", radio: 2, taken: true, heard: true},
		{name: "exact on the frequency", text: "request taxi", local: "exact", radio: 2, taken: true, heard: true},
		{name: "another frequency", text: "two, engage bandits", local: "exact", radio: 1},
		{name: "callsign on another frequency", text: "Colt 1-1, radio check", local: "none", radio: 1},
		{name: "ATC on another frequency", text: "Batumi Tower, Colt 1-1, radio check", local: "none", radio: 1, taken: true, why: "aucune station sur 305.000"},
		{name: "radios not read", text: "two, engage bandits", local: "exact", radio: 2, blind: true, taken: true, why: "cannot tell"},
		{name: "keys not read", text: "two, engage bandits", local: "exact", taken: true, why: "cannot tell"},
	} {
		b := newBridged(t)
		b.Cfg.UI = "en"
		b.Mode = func() (shared, active, group bool) { return true, false, false }
		if c.blind {
			b.Sets = nil
		}
		b.keys(-1, false)
		m := b.call("a", c.text, c.local, c.radio)
		if why, _ := m["why"].(string); m["taken"] != c.taken || m["heard"] != c.heard || !strings.HasPrefix(why, c.why) || (why == "") != (c.why == "") || b.said("moi") != 0 {
			t.Errorf("%s: %v, %d messages", c.name, m, b.said("moi"))
		}
	}
}

// An older program is told to update, once in the window.
func TestBridgeTooOld(t *testing.T) {
	b := newBridged(t)
	n := b.said("info")
	for range 3 {
		if _, why := b.do(`"do":"press","id":"a","radio":0`); why != "version" {
			t.Errorf("%q", why)
		}
	}
	if n = b.said("info") - n; n != 1 {
		t.Errorf("said %d times", n)
	}
}

// parked puts the Hornet on the parking area, with its second radio on the frequency of the ground.
func (b *bridged) parked() {
	lat, lon := geo.Batumi.Geo(geo.Batumi.Parking)
	b.Under(func() { b.E.Tr.Own = nil })
	r := [][]float64{{38, 305e6, 1}, {39, onGround().Hz, 1}}
	b.Link.OnExport(dcs.ExportMsg{K: "o", ID: "1", Type: "FA-18C_hornet", Lat: lat, Lon: lon, R: &r})
}
