package app

import (
	"strings"
	"testing"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/app/core"
	"ogma/internal/app/voices"
	"ogma/internal/config"
	"ogma/internal/domain/geo"
)

// short sets a delay of the settings for one test.
func short(t *testing.T, x *time.Duration, d time.Duration) {
	old := *x
	*x = d
	t.Cleanup(func() { *x = old })
}

// The radio is the one of the SRS key when it was held, even if the press is announced late, if the pilot
// turns the radio, or if the cockpit is no longer read.
func TestBridgeLatePress(t *testing.T) {
	for name, late := range map[string]bool{"announced in time": false, "announced late": true} {
		b := newBridged(t)
		b.keys(2, true)
		b.do(`"do":"hello"`)
		if !late {
			b.do(`"do":"press","id":"a"`)
		}
		b.Under(func() { b.Sets[1].MHz = 305 })
		b.keys(-1, false)
		if b.do(`"do":"hello"`); late {
			b.do(`"do":"press","id":"a"`)
		}
		b.Under(func() { b.RadiosAt = time.Time{} })
		if m := b.call("a", "zorglub gloubi", "none", 0); m["by"] != "frequency" {
			t.Errorf("%s: %v", name, m)
		}
	}
}

// The press comes just before Ogma sees the SRS key.
func TestBridgeEarlyPress(t *testing.T) {
	b := newBridged(t)
	b.keys(-1, false)
	b.do(`"do":"press","id":"a"`)
	b.keys(2, true)
	b.do(`"do":"hello"`)
	b.keys(-1, false)
	if m := b.call("a", "zorglub gloubi", "none", 0); m["by"] != "frequency" {
		t.Errorf("%v", m)
	}
}

// Each message keeps its own radio, and one that comes after the other program gave up does nothing.
func TestBridgeCrossed(t *testing.T) {
	b := newBridged(t)
	b.keys(1, true)
	b.do(`"do":"press","id":"a"`)
	b.keys(-1, false)
	b.do(`"do":"hello"`)
	b.keys(2, true)
	b.do(`"do":"press","id":"b"`)
	if m := b.call("a", "Batumi Tower, Colt 1-1, radio check", "none", 0); m["taken"] != true || m["heard"] != false || m["by"] != "name" || !b.Talking {
		t.Errorf("transcribed while the next one is said: %v, talking %t", m, b.Talking)
	}
	b.do(`"do":"release","id":"b"`)
	b.keys(-1, false)
	b.do(`"do":"hello"`)
	b.keys(2, true)
	b.do(`"do":"press","id":"c"`)
	n := b.said("moi")
	if m := b.call("b", "Batumi Tower, Colt 1-1, radio check", "none", 0); m["taken"] != true || m["heard"] != false || m["why"] == "" || b.said("moi") != n || !b.Talking {
		t.Errorf("after its release: %v, %d messages, talking %t", m, b.said("moi")-n, b.Talking)
	}
}

// A release that is lost does not hold the radio for ever, even if the other program still says hello.
func TestBridgeLostRelease(t *testing.T) {
	short(t, &config.Bridge.Late, 50*time.Millisecond)
	for name, set := range map[string]func(t *testing.T, b *bridged){
		"held for too long": func(t *testing.T, b *bridged) { short(t, &config.Bridge.PressMax, 100*time.Millisecond) },
		"the SRS key is up": func(t *testing.T, b *bridged) { b.keys(2, true) },
	} {
		t.Run(name, func(t *testing.T) {
			b := newBridged(t)
			set(t, b)
			b.do(`"do":"press","id":"a"`)
			b.keys(-1, false)
			soon(t, "the radio is free", func() bool {
				b.do(`"do":"hello"`)
				return !core.Locked(b.State, func() bool { return b.Talking })
			})
			if m := b.call("a", "Batumi Tower, Colt 1-1, radio check", "none", 0); m["heard"] != true {
				t.Errorf("its message comes at last: %v", m)
			}
			b.Life.End(time.Second)
		})
	}
}

// In Shared mode, a radio that the aircraft does not describe is unknown, not silent.
func TestBridgeUnreadRadio(t *testing.T) {
	b := newBridged(t)
	b.Mode = func() (shared, active, group bool) { return true, false, false }
	r := [][]float64{{38, 0, 0}, {39, 131e6, 1}}
	b.Link.OnExport(dcs.ExportMsg{K: "o", ID: "1", Type: "FA-18C_hornet", Lat: geo.Batumi.Lat, Lon: geo.Batumi.Lon, R: &r})
	for dev, taken := range map[int]bool{39: true, 0: false} {
		b.Under(func() { b.Sets[1].None, b.Sets[1].Dev = true, dev })
		if m := b.call("a"+string(rune('0'+dev%10)), "request taxi", "exact", 2); m["taken"] != taken || m["heard"] != false {
			t.Errorf("device %d: %v", dev, m)
		}
	}
}

// slow is a recognition that answers when the test says so.
type slow struct {
	understood
	wait chan bool
}

func (s *slow) Transcribe([]float32, int) string { <-s.wait; return s.text }

// The key of Ogma was down before the other program came: Ogma records that message itself, and nobody else
// gets it, however long the transcription takes.
func TestBridgeOwnRecording(t *testing.T) {
	for _, c := range []struct {
		name     string
		told     bool    // the other program announces the press
		seconds  float64 // recorded by Ogma
		heard    string  // by Ogma
		text     string  // by the other program
		pending  bool    // the call comes before the transcription of Ogma
		own, why bool
	}{
		{name: "announced", told: true, seconds: 2, heard: "request taxi", text: "request taxi", own: true},
		{name: "announced, other words", told: true, seconds: 2, heard: "request taxi", text: "two engage", own: true},
		{name: "not announced", seconds: 2, heard: "request taxi", text: "request a taxi", own: true},
		{name: "not announced, slow", seconds: 2, heard: "request taxi", text: "two engage", pending: true, own: true},
		{name: "not announced, other words", seconds: 2, heard: "request taxi", text: "two engage", why: true},
		{name: "too short for Ogma", seconds: 0.1, text: "two engage"},
		{name: "too short, announced", told: true, seconds: 0.1, text: "two engage"},
		{name: "nothing heard", seconds: 2, text: "two engage"},
	} {
		b := newBridged(t)
		rec, mic := &slow{understood{text: c.heard}, make(chan bool, 1)}, &openMic{seconds: c.seconds}
		k := voices.Keying{A: b.Voices}
		k.Set(true, 0, mic, rec)
		if c.told {
			b.do(`"do":"press","id":"a"`)
		} else {
			b.do(`"do":"hello"`)
		}
		k.Set(false, 0, mic, rec)
		if !c.pending {
			rec.wait <- true
			if c.seconds > 1 {
				soon(t, c.name, func() bool { return b.lastOf("moi") != "" || strings.HasPrefix(b.lastOf("info"), "Rien entendu") })
			}
		}
		m := b.call("a", c.text, "exact", 0)
		if m["taken"] != (c.own || c.why) || (m["by"] == "own") != c.own || (m["why"] != "") != c.why {
			t.Errorf("%s: %v", c.name, m)
		}
		if c.pending {
			rec.wait <- true
			continue
		}
		if m = b.call("b", c.text, "exact", 0); m["taken"] != false {
			t.Errorf("%s: the recording counts for the next message too: %v", c.name, m)
		}
	}
}

// The two programs see the key at the same time: only one of them records it.
func TestBridgeSameKey(t *testing.T) {
	b := newBridged(t)
	mic := &openMic{seconds: 2}
	k := voices.Keying{A: b.Voices}
	b.do(`"do":"press","id":"a","radio":2`) // just before Ogma, which has read its key, records
	k.Set(true, 2, mic, b.Rec)
	k.Set(false, 2, mic, b.Rec)
	if mic.started != 0 || !b.Talking {
		t.Errorf("recorded %d times, talking %t", mic.started, b.Talking)
	}
	if m := b.call("a", "zorglub gloubi", "none", 0); m["by"] != "frequency" {
		t.Errorf("%v", m)
	}
}
