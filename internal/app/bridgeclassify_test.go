package app

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"ogma/internal/app/core"
	"ogma/internal/config"
	"ogma/internal/domain/atc/desk"
)

const classify = `,"canClassify":true`

// newReading is a bridge whose other program tells what the messages mean, with the radio on the ground frequency.
func newReading(t *testing.T) *bridged {
	b := newBridged(t)
	b.parked()
	b.keys(2, true)
	return b
}

func (b *bridged) reads(id, act, intent string, sure bool) map[string]any {
	b.t.Helper()
	m, why := b.do(fmt.Sprintf(`"do":"classified","id":%q,"act":%q,"intent":%q,"sure":%t`, id, act, intent, sure))
	if why != "" {
		b.t.Fatalf("classified: %s", why)
	}
	return m
}

func wanted(m map[string]any) (w map[string]any, intents string) {
	w, _ = m["classify"].(map[string]any)
	l, _ := w["intents"].([]any)
	for _, x := range l {
		x := x.(map[string]any)
		intents += "|" + x["id"].(string)
		if x["desc"] == "" {
			intents += "?"
		}
	}
	return w, intents + "|"
}

// A message for ATC waits for its meaning. What the other program finds is used, and ATC answers once.
func TestClassify(t *testing.T) {
	b := newReading(t)
	m := b.send(b.begin("a").end("let's get this thing rolling"), classify)
	w, l := wanted(m)
	if m["taken"] != true || m["heard"] != true || m["by"] != "frequency" || w["phase"] != "ground" || w["asking"] != "" || w["readback"] != false {
		t.Fatalf("%v", m)
	}
	if !strings.Contains(l, "|taxi|") || !strings.Contains(l, "|mayday|") || strings.Contains(l, "downwind") || strings.Contains(l, "affirm") || strings.Contains(l, "?") {
		t.Errorf("intents %s", l)
	}
	if b.said("moi") != 0 {
		t.Error("ATC does not wait")
	}
	if m = b.reads("a", "request", "taxi", true); m["heard"] != true || !strings.Contains(b.lastOf("atc"), "holding point") {
		t.Errorf("%v, ATC said %q", m, b.lastOf("atc"))
	}
	n := b.said("atc")
	b.reads("a", "request", "taxi", true)
	b.reads("unknown", "request", "taxi", true)
	if m := b.send((&sentence{id: "a", from: time.Now()}).end("let's get this thing rolling"), classify); m["classify"] != nil || b.said("atc") != n || b.said("moi") != 1 {
		t.Errorf("answered twice: %v", m)
	}
}

// What is not for ATC, an emergency in clear words, and a program without a model ask for nothing.
func TestClassifyNothing(t *testing.T) {
	for _, c := range []struct {
		name, text, more string
		radio            int
		taken            bool
	}{
		{name: "another frequency", text: "two, engage bandits", more: classify, radio: 1},
		{name: "mayday", text: "mayday, engine fire", more: classify, radio: 2, taken: true},
		{name: "no model", text: "request taxi", radio: 2, taken: true},
		{name: "nothing", text: " ", more: classify, radio: 2},
	} {
		b := newReading(t)
		b.keys(c.radio, true)
		m := b.send(b.begin("a").end(c.text), c.more)
		if m["classify"] != nil || m["taken"] != c.taken || (b.said("atc") > 0) != c.taken {
			t.Errorf("%s: %v, ATC said %q", c.name, m, b.lastOf("atc"))
		}
	}
}

// Whatever the other program answers, nothing is cleared that the pilot has not asked for.
func TestClassifySafe(t *testing.T) {
	for _, c := range []struct {
		text, act, intent string
		sure              bool
		want, never       string
	}{
		{text: "request taxi", act: "", want: "holding point"}, // its model has failed: the rules of ATC
		{text: "request taxi", act: "none", want: "confirm taxi", never: "holding point"},
		{text: "request taxi", act: "dance", intent: "taxi", sure: true, want: "confirm taxi", never: "holding point"},
		{text: "let's get this thing rolling", act: "request", intent: "downwind", sure: true, never: "downwind"},
		{text: "let's get this thing rolling", act: "request", intent: "taxi", want: "confirm taxi", never: "holding point"},
		{text: "let's get this thing rolling", act: "refusal", never: "holding point"},
		{text: "we cannot taxi", act: "request", intent: "taxi", sure: true, want: "confirm taxi", never: "holding point"},
		{text: "flames everywhere", act: "emergency", sure: true, want: "roger mayday"},
		{text: "sounds great", act: "yes", sure: true, never: "holding point"},
	} {
		b := newReading(t)
		if w, _ := wanted(b.send(b.begin("a").end(c.text), classify)); w == nil {
			t.Fatalf("%q is not read", c.text)
		}
		b.reads("a", c.act, c.intent, c.sure)
		if s := b.lastOf("atc"); !strings.Contains(s, c.want) || c.never != "" && strings.Contains(s, c.never) {
			t.Errorf("%q read as %s %s, sure %t: ATC said %q", c.text, c.act, c.intent, c.sure, s)
		}
	}
}

// A yes of the other program only answers a question that the pilot had heard.
func TestClassifyYes(t *testing.T) {
	b := newReading(t)
	early := b.begin("a")
	time.Sleep(3 * time.Millisecond)
	early.end("sounds great")
	b.send(b.begin("q").end("request taxi unless told otherwise"), "")
	if s := b.lastOf("atc"); !strings.Contains(s, "confirm taxi") {
		t.Fatalf("ATC said %q", s)
	}
	if w, _ := wanted(b.send(early, classify)); w["asking"] != "" {
		t.Errorf("a question it cannot answer: %v", w["asking"])
	}
	if b.reads("a", "yes", "", true); strings.Contains(b.lastOf("atc"), "holding point") {
		t.Errorf("before the question: ATC said %q", b.lastOf("atc"))
	}
	time.Sleep(3 * time.Millisecond)
	if w, _ := wanted(b.send(b.begin("b").end("sounds great"), classify)); w["asking"] != "taxi" {
		t.Errorf("%v", w["asking"])
	}
	if b.reads("b", "yes", "", true); !strings.Contains(b.lastOf("atc"), "holding point") {
		t.Errorf("after the question: ATC said %q", b.lastOf("atc"))
	}
}

// Without an answer, ATC decides by itself, and the answer that comes later does nothing. Its own model is then
// asked, but never after the other program has answered.
func TestClassifyLate(t *testing.T) {
	short(t, &config.Bridge.Classify, 50*time.Millisecond)
	b := newReading(t)
	asked := 0
	b.Under(func() { b.E.Doubt = func(desk.Doubt) bool { asked++; return false } })
	b.send(b.begin("a").end("request taxi"), classify)
	soon(t, "ATC decides by itself", func() bool { return strings.Contains(b.lastOf("atc"), "holding point") })
	n := b.said("atc")
	if b.reads("a", "refusal", "", true); b.said("atc") != n || b.said("moi") != 1 {
		t.Errorf("the late answer counts: ATC said %q", b.lastOf("atc"))
	}
	b.send(b.begin("b").end("could we proceed towards the threshold"), classify)
	b.reads("b", "none", "", false)
	if got := core.Locked(b.State, func() int { return asked }); got != 0 {
		t.Errorf("asked %d times after the other program", got)
	}
	b.send(b.begin("c").end("could we proceed towards that threshold"), classify)
	soon(t, "the model of Ogma is asked", func() bool { return core.Locked(b.State, func() bool { return asked == 1 }) })
}

// The messages are heard in the order they were said, whatever the order of the answers.
func TestClassifyOrder(t *testing.T) {
	b := newReading(t)
	x := b.begin("a").end("radio check number one")
	time.Sleep(3 * time.Millisecond)
	y := b.begin("b").end("radio check number two")
	b.send(y, classify)
	b.send(x, classify)
	b.reads("b", "question", "radiocheck", true)
	if n := b.said("moi"); n != 0 {
		t.Errorf("%d messages heard before the first one", n)
	}
	b.reads("a", "question", "radiocheck", true)
	if b.said("moi") != 2 || b.lastOf("moi") != y.text {
		t.Errorf("%d messages, the last is %q", b.said("moi"), b.lastOf("moi"))
	}
	b.send(b.begin("c").end("radio check number three"), classify)
	if m := b.send(b.begin("d").end("radio check number four"), ""); m["heard"] != true || b.said("moi") != 4 || b.lastOf("moi") != "radio check number four" {
		t.Errorf("%v, %d messages", m, b.said("moi"))
	}
}
