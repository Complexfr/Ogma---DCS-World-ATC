package app

import (
	"strings"
	"testing"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/adapter/srs"
	"ogma/internal/app/core"
	"ogma/internal/config"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
	"ogma/internal/testkit"
)

// keys sets the SRS keys held: the radio selected, 0 if none, and whether they transmit.
func (b *bridged) keys(radio int, on bool) {
	b.Under(func() { b.Voices.Keys = func() (int, bool) { return radio, on } })
}

// The other program does not know the radio: Ogma reads the SRS keys. The key that only transmits uses the
// last radio selected, and a short press that was not announced uses the last one that transmitted.
func TestBridgeSrsKeys(t *testing.T) {
	b := newBridged(t)
	b.keys(2, false)
	b.do(`"do":"hello"`)
	b.keys(0, true)
	if m, _ := b.do(`"do":"press","id":"a"`); m["radio"] != 2.0 {
		t.Errorf("the key that only transmits: %v", m)
	}
	b.keys(-1, false)
	if m := b.call("a", "zorglub gloubi", "none", 0); m["by"] != "frequency" {
		t.Errorf("announced: %v", m)
	}
	b.keys(2, true)
	b.do(`"do":"hello"`)
	b.keys(-1, false)
	if m := b.call("b", "zorglub gloubi", "none", 0); m["by"] != "frequency" {
		t.Errorf("not announced: %v", m)
	}
	if m := b.call("c", "zorglub gloubi", "none", 0); m["by"] != "none" {
		t.Errorf("the radio of the message before is used again: %v", m)
	}
}

// A message that arrives late does not release the key held since.
func TestBridgeLateCall(t *testing.T) {
	b := newBridged(t)
	b.do(`"do":"press","id":"a","radio":1`)
	b.do(`"do":"release","id":"a"`)
	b.do(`"do":"press","id":"b","radio":2`)
	b.call("a", "two, engage bandits", "none", 1)
	if !b.Talking || b.TxRadio != 2 {
		t.Errorf("talking %t on %d", b.Talking, b.TxRadio)
	}
	if m := b.call("b", "zorglub gloubi", "none", 2); m["by"] != "frequency" || b.Talking {
		t.Errorf("%v, talking %t", m, b.Talking)
	}
}

// In Shared mode, ATC hears what goes out on its frequencies, whatever the bridge answers: nothing of it is
// left to the other program. This Ogma does not control here, so only the keys tell what went out.
func TestBridgeSharedKeys(t *testing.T) {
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
		b.keys(-1, false)
		b.Mode = func() (shared, active, group bool) { return true, false, false }
		if c.blind {
			b.Sets = nil
		}
		m := b.call("a", c.text, c.local, c.radio)
		if why, _ := m["why"].(string); m["taken"] != c.taken || m["heard"] != c.heard || !strings.HasPrefix(why, c.why) || (why == "") != (c.why == "") || b.said("moi") != 0 {
			t.Errorf("%s: %v, %d messages", c.name, m, b.said("moi"))
		}
	}
}

// onServer is an Ogma that controls for a fake SRS server, and its player there.
type onServer struct {
	*bridged
	me *srs.Net
}

func newOnServer(t *testing.T, text string) onServer {
	server := testkit.NewFakeSRS(t)
	a, _, u, _ := inFlight(t)
	a.Cfg.Shared, a.Cfg.SrsManual, a.Cfg.SrsAddr, a.Cfg.Bridge, a.Cfg.Pilot = true, true, server.Addr, true, "Zorglub"
	a.Under(a.Sharing.SetShared)
	a.Life.Go(a.ticks)
	t.Cleanup(func() { a.Life.End(time.Second); a.Under(a.Sharing.Leave) })
	b := &bridged{a, window{a.routes()}, t}
	b.keys(-1, false)
	u.text = text
	soon(t, "Ogma controls", func() bool { return core.Locked(a.State, func() bool { return !a.Standby() }) })
	me := srs.NewNet(server.Addr, func(srs.Talk) {})
	t.Cleanup(me.Close)
	me.Pose("Zorglub", 2, 101)
	me.Listen(map[int][]srs.Tuning{2: {onGround()}})
	soon(t, "the player is seen on the server", func() bool {
		return core.Locked(a.State, func() bool { _, ok := a.Sharing.HostSpoke(); return ok })
	})
	return onServer{b, me}
}

func onGround() srs.Tuning { return srs.Tuning{Hz: geo.Batumi.Freqs(station.Ground)[0] * 1e6} }

// say transmits one second of voice on the frequency of the ground, until ATC has it all.
func (s onServer) say() {
	s.t.Helper()
	done := make(chan bool)
	s.me.Say(2, onGround(), func() []float32 { return make([]float32, srs.Rate) }, func() {}, func() { close(done) })
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		s.t.Fatal("the message does not leave")
	}
	time.Sleep(2 * config.Srs.VoiceEnd)
}

// The Ogma that controls hears the voice of its own player on the SRS server: it knows what went out.
func TestBridgeSharedVoice(t *testing.T) {
	const text = "two, engage bandits"
	b := newOnServer(t, text)
	b.do(`"do":"press","id":"a"`)
	if m := b.call("a", text, "exact", 0); m["taken"] != false {
		t.Errorf("nothing went out: %v", m)
	}
	b.do(`"do":"press","id":"b"`)
	b.say()
	if m := b.call("b", text, "exact", 0); m["taken"] != true || m["heard"] != true || m["by"] != "srs" {
		t.Errorf("ATC has heard it: %v", m)
	}
	b.do(`"do":"press","id":"c"`)
	if m := b.call("c", text, "exact", 0); m["taken"] != false {
		t.Errorf("the message before is counted again: %v", m)
	}
	b.say()
	b.do(`"do":"press","id":"d"`) // the order has waited, the message is over
	if m := b.call("d", text, "exact", 0); m["taken"] != true || m["heard"] != true {
		t.Errorf("announced late: %v", m)
	}
	b.say()
	if m := b.call("e", text, "exact", 0); m["taken"] != true || m["heard"] != true {
		t.Errorf("not announced: %v", m)
	}
	if m := b.call("f", text, "exact", 0); m["taken"] != false {
		t.Errorf("not announced, the message before is counted again: %v", m)
	}
}

// A message released without a transcription was heard by ATC all the same: the next one is not taken for it.
func TestBridgeSharedRelease(t *testing.T) {
	const text = "two, engage bandits"
	b := newOnServer(t, text)
	b.do(`"do":"press","id":"a"`)
	b.say()
	b.do(`"do":"release","id":"a"`)
	b.do(`"do":"press","id":"b"`)
	if m := b.call("b", text, "exact", 0); m["taken"] != false {
		t.Errorf("released: %v", m)
	}
}

// The SRS key was held on a frequency of ATC, but the server has heard nothing: the message may be on its way.
func TestBridgeSharedLost(t *testing.T) {
	b := newOnServer(t, "")
	b.Under(func() { b.Cfg.Source = "dcs" })
	hz := onGround().Hz
	r := [][]float64{{1, hz, 1}, {2, hz, 1}}
	b.Link.OnExport(dcs.ExportMsg{K: "o", ID: "1", Type: "F-16C_50", Lat: geo.Batumi.Lat, Lon: geo.Batumi.Lon, R: &r})
	b.keys(1, true)
	b.do(`"do":"press","id":"a"`)
	b.keys(-1, false)
	if m := b.call("a", "two, engage bandits", "exact", 0); m["taken"] != true || m["heard"] != false || m["why"] == "" {
		t.Errorf("%v", m)
	}
}
