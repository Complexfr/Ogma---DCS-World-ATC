package atc

import (
	"slices"
	"strings"
	"testing"
	"time"

	"ogma/internal/config"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

const unclearTaxi = "Colt 1-1, could we proceed towards the threshold"

// doubting is an engine whose messages not understood are kept instead of being asked elsewhere.
type doubting struct {
	*Engine
	p      *model.Pilot
	now    time.Time
	said   []string
	doubts []desk.Doubt
	taught map[string]int
}

func newDoubting(ground bool) *doubting {
	d := &doubting{now: time.Now(), taught: map[string]int{}}
	d.Engine = Open(geo.Batumi, desk.Ports{
		Now: func() time.Time { return d.now },
		Out: func(p *model.Pilot, s string) {
			d.said = append(d.said, s)
			p.Airing(p.Msgs, d.now)
			p.Aired(p.Msgs, d.now)
		},
		Doubt: func(x desk.Doubt) bool { d.doubts = append(d.doubts, x); return true },
		Teach: func(_ *model.Pilot, _, norm, in string, w int) { d.taught[in] += w },
	})
	agl := 900.0
	if ground {
		agl = 0
	}
	d.Tr.SetOwn(traffic.Obs{ID: "1", Type: "F-16C_50", Lat: geo.Batumi.Lat, Lon: geo.Batumi.Lon + 0.01, AltM: 10 + agl, AGLm: agl}, d.now)
	d.p = d.Pilot("own", "Colt 1-1")
	d.p.Svc, d.p.Rwy, d.p.Contacted, d.p.Greeted = station.Ground, "13", true, true
	return d
}

func (d *doubting) last() string {
	if len(d.said) == 0 {
		return ""
	}
	return d.said[len(d.said)-1]
}

// A message that is not understood leaves ATC silent; the request proposed is confirmed by the pilot
// before anything is done, and is taught only a little.
func TestDoubtConfirmed(t *testing.T) {
	d := newDoubting(true)
	if d.Hear(d.p, unclearTaxi); len(d.doubts) != 1 || len(d.said) != 0 {
		t.Fatalf("%d doubts, ATC said %q", len(d.doubts), d.said)
	}
	x := d.doubts[0]
	if !x.Ground || x.Air || !slices.Contains(x.Choices, "taxi") || !strings.Contains(x.Heard, "towards the threshold") {
		t.Errorf("doubt: %+v", x)
	}
	if !d.Settle(x, "taxi") || !strings.Contains(d.last(), "confirm taxi") || d.p.Hold != nil {
		t.Fatalf("ATC said %q", d.said)
	}
	if d.Hear(d.p, "affirm"); d.p.Hold == nil && !strings.Contains(d.last(), "taxi") || d.taught["taxi"] != 1 {
		t.Errorf("after affirm: %q, taught %v", d.last(), d.taught)
	}
}

// Without an answer, with one that is not in the list, or after "negative", ATC does nothing.
func TestDoubtRefused(t *testing.T) {
	for _, in := range []string{"", "mayday", "goaround", "nonsense"} {
		d := newDoubting(true)
		d.Hear(d.p, unclearTaxi)
		if !d.Settle(d.doubts[0], in) || d.p.Confirm != nil && !d.p.Confirm.Guess || strings.Contains(d.last(), "confirm taxi") || d.last() == "" {
			t.Errorf("%q: ATC said %q", in, d.said)
		}
	}
	d := newDoubting(true)
	d.Hear(d.p, unclearTaxi)
	d.Settle(d.doubts[0], "taxi")
	if d.Hear(d.p, "negative"); d.p.Confirm != nil || d.p.Hold != nil || d.taught["taxi"] > 0 {
		t.Errorf("after negative: %q, taught %v", d.last(), d.taught)
	}
}

// A request that ATC would have confirmed is asked elsewhere first. Without a better one, ATC asks its own
// question, and a yes teaches as much as without help.
func TestDoubtNotSure(t *testing.T) {
	for in, c := range map[string]struct {
		asks string
		sure bool // the request confirmed is the one the rules had found
	}{
		"circuits": {asks: "confirm " + phrase.Intents["circuits"].Ask},
		"goaround": {asks: "confirm going around", sure: true},
		"":         {asks: "confirm going around", sure: true},
		"nonsense": {asks: "confirm going around", sure: true},
	} {
		d := newDoubting(false)
		d.p.Svc, d.p.Phase = station.Tower, model.PhPattern
		q := d.Hear(d.p, "Colt 1-1, can we do a few more laps around the field")
		if q.Intent != "goaround" || q.Score < config.Hearing.Heard || q.Score >= config.Hearing.Sure {
			t.Fatalf("this message no longer tests anything: %s %.2f", q.Intent, q.Score)
		}
		if len(d.doubts) != 1 || len(d.said) != 0 || d.p.Confirm != nil {
			t.Fatalf("%d doubts, ATC said %q", len(d.doubts), d.said)
		}
		if !d.Settle(d.doubts[0], in) || !strings.Contains(d.last(), c.asks) || d.p.Confirm == nil || d.p.Confirm.Aided == c.sure {
			t.Errorf("%q: ATC said %q, confirms %+v", in, d.said, d.p.Confirm)
		}
	}
}

// An answer that comes after something else has happened proposes nothing.
func TestDoubtLate(t *testing.T) {
	for name, c := range map[string]struct {
		change func(d *doubting)
		speaks bool // ATC still asks its usual question
	}{
		"the pilot spoke":   {change: func(d *doubting) { d.now = d.now.Add(time.Second); d.Hear(d.p, "Colt 1-1, radio check") }},
		"another position":  {change: func(d *doubting) { d.p.Svc = station.Tower }},
		"another airfield":  {change: func(d *doubting) { d.SetField(geo.FieldNamed("Caucase", "Kutaisi")) }},
		"ATC spoke":         {change: func(d *doubting) { d.Say(d.p, "", "", "hold position") }, speaks: true},
		"an emergency":      {change: func(d *doubting) { d.p.Emerg = 7700 }, speaks: true},
		"the pilot is gone": {change: func(d *doubting) { delete(d.Pilots, "own") }},
	} {
		d := newDoubting(true)
		d.Hear(d.p, unclearTaxi)
		c.change(d)
		n := len(d.said)
		if ok := d.Settle(d.doubts[0], "taxi"); ok != c.speaks || len(d.said) > n != c.speaks || strings.Contains(d.last(), "confirm taxi") {
			t.Errorf("%s: settled %t, ATC said %q", name, ok, d.said[n:])
		}
	}
}

// What ATC was going to say first is not lost, and is not said twice.
func TestDoubtKeepsStart(t *testing.T) {
	d := newDoubting(true)
	d.p.Pre = "use standard phraseology, "
	if d.Hear(d.p, unclearTaxi); d.p.Pre != "" {
		t.Errorf("still waiting to be said: %q", d.p.Pre)
	}
	if d.Settle(d.doubts[0], "taxi"); !strings.Contains(d.last(), "use standard phraseology, confirm taxi") || d.p.Pre != "" {
		t.Errorf("ATC said %q, then %q", d.last(), d.p.Pre)
	}
}

// These messages never leave the engine.
func TestNoDoubt(t *testing.T) {
	for name, c := range map[string]struct {
		say string
		set func(d *doubting)
	}{
		"understood":     {say: "Colt 1-1, request taxi"},
		"callsign only":  {say: "Colt 1-1"},
		"one word":       {say: "Colt 1-1, zorglub"},
		"negation":       {say: "Colt 1-1, we could not proceed towards the threshold"},
		"distress":       {say: "Colt 1-1, there is smoke towards the threshold"},
		"long":           {say: "Colt 1-1, " + strings.Repeat("rolling along here ", 12)},
		"emergency":      {say: unclearTaxi, set: func(d *doubting) { d.p.Emerg = 7700 }},
		"code expected":  {say: unclearTaxi, set: func(d *doubting) { d.p.XP.Wait = true }},
		"en-route":       {say: unclearTaxi, set: func(d *doubting) { d.p.Svc = station.Civil }},
		"nobody listens": {say: unclearTaxi, set: func(d *doubting) { d.Doubt = nil }},
	} {
		d := newDoubting(true)
		if c.set != nil {
			c.set(d)
		}
		if d.Hear(d.p, c.say); len(d.doubts) != 0 {
			t.Errorf("%s: %q leaves the engine", name, c.say)
		}
	}
}

// A port that refuses changes nothing of what ATC says.
func TestDoubtRefusedByPort(t *testing.T) {
	a, b := newDoubting(true), newDoubting(true)
	a.Doubt, b.Doubt = nil, func(desk.Doubt) bool { return false }
	a.Hear(a.p, unclearTaxi)
	b.Hear(b.p, unclearTaxi)
	if len(a.said) == 0 || !slices.Equal(a.said, b.said) {
		t.Errorf("%q, want %q", b.said, a.said)
	}
}

// What may be proposed: nothing dangerous to guess, nothing absurd, always something to confirm.
func TestDoubtChoices(t *testing.T) {
	ground, air := newDoubting(true), newDoubting(false)
	g, a := ground.choices(ground.p), air.choices(air.p)
	for _, l := range [][]string{g, a} {
		for _, in := range l {
			if x := phrase.Intents[in]; x.Ask == "" || x.Fixed {
				t.Errorf("%s may be proposed", in)
			}
		}
		for _, in := range []string{"mayday", "pan", "fault", "minfuel", "emdescent", "assist", "souls", "efato", "scramble", "split", "cancelifr", "leave", "sight", "affirm", "negative"} {
			if slices.Contains(l, in) {
				t.Errorf("%s may be proposed", in)
			}
		}
	}
	for _, in := range []string{"startup", "shutdown", "lineup", "takeoff", "intersection"} {
		if slices.Contains(a, in) {
			t.Errorf("%s may be proposed in flight", in)
		}
	}
	if slices.Contains(g, "goaround") || !slices.Contains(g, "taxi") || slices.Contains(a, "taxi") || !slices.Contains(a, "goaround") {
		t.Errorf("on the ground %v, in flight %v", g, a)
	}
}

// Only a plain yes, in answer to the question, carries out what a model proposed.
func TestDoubtPlainYes(t *testing.T) {
	const taxi, again, other = "holding point", "confirm taxi", "roger, say your request"
	later := func(d *doubting) { d.now = d.now.Add(time.Minute) }
	for _, c := range []struct {
		say, want string
		before    func(d *doubting)
	}{
		{say: "affirm", want: taxi},
		{say: "affirmative, Colt 1-1", want: taxi},
		{say: "yes", want: taxi},
		{say: "confirm", want: taxi},
		{say: "request taxi", want: taxi}, // asked for in clear words
		{say: "negative", want: other},
		{say: "unable to taxi", want: other},
		{say: "cancel taxi", want: other},
		{say: "not correct", want: other},
		{say: "no, not affirm", want: other},
		{say: "roger", want: again},
		{say: "yes sir", want: taxi},
		{say: "affirm, taxi", want: taxi},
		{say: "roger mayday", want: "mayday"},
		{say: "affirm, pan pan, bird strike", want: "bird strike"},
		{say: "affirm, both engines out", want: "say your request"},
		{say: "confirm QNH", want: "pressure"},
		{say: "confirm frequency", want: "say again the station"},
		{say: "cancel startup", want: "roger."},
		{say: "not ready to taxi", want: other},
		{say: "roger", before: func(d *doubting) { d.Say(d.p, "", "", "hold position") }, want: "hold position"},
		{say: "affirm", before: func(d *doubting) { d.Say(d.p, "", "", "hold position") }, want: "hold position"},
		{say: "affirm", before: later},
		{say: "cancel taxi", before: later, want: "roger"},
		{say: "unable to taxi", before: later, want: "roger"},
		{say: "affirm", before: func(d *doubting) { d.ByCrew = true }, want: again},
		{say: "request confirm runway", before: func(d *doubting) { d.ByCrew = true }, want: "runway"},
		{say: "affirm", before: func(d *doubting) { d.p.Airs = nil }, want: again},
		{say: "affirm", before: func(d *doubting) { d.Began = d.now.Add(-time.Second) }, want: again},
		{say: "affirm", before: func(d *doubting) { d.Began = d.now.Add(time.Second) }, want: taxi},
	} {
		d := newDoubting(true)
		d.Hear(d.p, unclearTaxi)
		d.Settle(d.doubts[0], "taxi")
		if c.before != nil {
			c.before(d)
		}
		if d.Hear(d.p, c.say); !strings.Contains(d.last(), c.want) || c.want != taxi && (d.taught["taxi"] > 0 || strings.Contains(d.last(), taxi)) {
			t.Errorf("%q: ATC said %q, taught %v", c.say, d.said, d.taught)
		}
	}
}

// The aircraft has taken off between the question and the answer: the request makes no sense any more.
func TestDoubtTakenOff(t *testing.T) {
	d := newDoubting(true)
	d.Hear(d.p, unclearTaxi)
	d.Settle(d.doubts[0], "taxi")
	for range 5 {
		d.now = d.now.Add(time.Second)
		d.Tr.SetOwn(traffic.Obs{ID: "1", Type: "F-16C_50", Lat: geo.Batumi.Lat, Lon: geo.Batumi.Lon + 0.01, AltM: 900, AGLm: 890}, d.now)
	}
	if d.Hear(d.p, "affirm"); d.last() != "Colt 1-1, say your request." || d.taught["taxi"] != 0 {
		t.Errorf("ATC said %q, taught %v", d.said, d.taught)
	}
}

// Even if nothing is learned, because the phrase is too long or the player does not want it.
func TestDoubtOnce(t *testing.T) {
	const long = "Colt 1-1, could we slowly proceed towards that distant threshold using those bright yellow markings"
	d := newDoubting(true)
	for _, answer := range []string{"affirm", "negative"} {
		d.Hear(d.p, long)
		if len(d.doubts) == 1 && answer == "affirm" {
			d.Settle(d.doubts[0], "taxi")
		}
		if len(d.doubts) != 1 || !strings.Contains(d.last(), "confirm taxi") {
			t.Fatalf("%d doubts, ATC said %q", len(d.doubts), d.said)
		}
		d.now = d.now.Add(time.Second)
		d.Hear(d.p, answer)
		d.p.Phase = model.PhNew // the same request makes sense again
	}
	if d.Hear(d.p, long); len(d.doubts) != 2 {
		t.Errorf("after a refusal: %d doubts, ATC said %q", len(d.doubts), d.said)
	}
}

// A phrase whose meaning the pilot has confirmed once is not asked elsewhere again.
func TestDoubtLearned(t *testing.T) {
	old := nlu.Learned
	nlu.Learned = &nlu.Lessons{Mine: map[string]*nlu.Lesson{}, Common: map[string]string{}, Own: true}
	t.Cleanup(func() { nlu.Learned = old })
	d := newDoubting(true)
	d.Teach = func(_ *model.Pilot, _, norm, in string, w int) { nlu.Learned.Teach("", norm, in, "", "", w) }
	d.Hear(d.p, unclearTaxi)
	d.Settle(d.doubts[0], "taxi")
	d.Hear(d.p, "affirm")
	d = newDoubting(true)
	if d.Hear(d.p, unclearTaxi); len(d.doubts) != 0 || !strings.Contains(d.last(), "confirm taxi") {
		t.Errorf("%d doubts, ATC said %q", len(d.doubts), d.said)
	}
}
