package atc

import (
	"slices"
	"strings"
	"testing"
	"time"

	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/nlu"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// cleared: ATC lets the aircraft do something.
func cleared(said string) bool {
	for _, x := range []string{"cleared", "approved", "taxi to", "line up", "holding point"} {
		if strings.Contains(said, x) {
			return true
		}
	}
	return false
}

// A message that takes something back never gives a clearance, whether ATC waits for an answer, has waited for one,
// or has asked nothing, and whether somebody else may be asked or not.
func TestRefusalClearsNothing(t *testing.T) {
	for _, say := range []string{
		"we cannot taxi", "unable takeoff", "unable to taxi due to brakes", "cancel the taxi clearance", "can't start up",
		"do not taxi yet", "we will not taxi", "hold the taxi for now", "taxi is not possible", "abort the taxi", "cancel start-up",
	} {
		for _, aid := range []bool{false, true} {
			for name, before := range map[string]func(d *doubting){
				"no question": func(*doubting) {},
				"a question": func(d *doubting) {
					d.confirm(d.p, nlu.Parsed{Intent: "taxi", Score: 0.6, Norm: "zorglub"})
				},
				"an old question": func(d *doubting) {
					d.confirm(d.p, nlu.Parsed{Intent: "taxi", Score: 0.6, Norm: "zorglub"})
					d.now = d.now.Add(time.Hour)
				},
			} {
				d := newDoubting(true)
				if !aid {
					d.Doubt = nil
				}
				before(d)
				n := len(d.said)
				d.Hear(d.p, "Colt 1-1, "+say)
				if l := strings.Join(d.said[n:], " "); cleared(l) || d.p.Hold != nil || d.p.Phase != "new" {
					t.Errorf("%s, aid %t: %q: ATC said %q, phase %s", name, aid, say, l, d.p.Phase)
				}
				if d.p.Confirm != nil && !d.p.Confirm.Aided && name != "no question" && d.p.Confirm.Norm == "zorglub" && nlu.Refuses(say) {
					t.Errorf("%s: %q leaves the question open", name, say)
				}
			}
		}
	}
}

// An emergency comes first, whatever the message refuses.
func TestEmergencyFirst(t *testing.T) {
	for _, say := range []string{"mayday, unable to land", "mayday, cancel taxi", "mayday mayday, we cannot land", "affirm, mayday, engine fire", "negative, mayday, engine fire"} {
		for _, asks := range []bool{false, true} {
			d := newDoubting(false)
			d.Doubt = nil
			d.p.Svc = station.Tower
			if asks {
				d.confirm(d.p, nlu.Parsed{Intent: "landing", Score: 0.6, Norm: "zorglub"})
			}
			if d.Hear(d.p, "Colt 1-1, "+say); !strings.Contains(d.last(), "roger mayday") {
				t.Errorf("%q, question %t: ATC said %q", say, asks, d.last())
			}
		}
	}
}

// Words that nothing explains may turn a request round: ATC asks, then acts on a yes.
func TestGuarded(t *testing.T) {
	d := newDoubting(true)
	d.Doubt = nil
	if d.Hear(d.p, "Colt 1-1, request taxi unless told otherwise"); d.last() != "Colt 1-1, confirm taxi." || d.p.Hold != nil {
		t.Fatalf("ATC said %q", d.last())
	}
	if d.Hear(d.p, "affirm"); !strings.Contains(d.last(), "holding point") {
		t.Errorf("ATC said %q", d.last())
	}
	d = newDoubting(true)
	d.Doubt = nil
	for range 4 {
		d.Hear(d.p, "Colt 1-1, request taxi unless told otherwise")
		d.now = d.now.Add(time.Minute)
	}
	if cleared(strings.Join(d.said, " ")) {
		t.Errorf("said often enough, it is cleared: %q", d.said)
	}
}

// What is, and what is not, a yes to a question of ATC, whoever found the request.
func TestYes(t *testing.T) {
	for _, aided := range []bool{false, true} {
		for say, yes := range map[string]bool{
			"affirm": true, "affirm, thank you": true, "yes sir": true, "confirm taxi": true, "that is correct": true, "affirm, request taxi": true,
			"is that correct?": false, "do I confirm?": false, "roger, is that correct?": false, "confirm QNH": false, "roger": false,
			"is that correct": false, "do I confirm": false, "affirm?": false, "yes, hold on": false, "affirm, unable": false,
			"two cancel attack": false, "abort mission": false, "cancel autopilot": false,
		} {
			d := newDoubting(true)
			d.Doubt = nil
			d.confirm(d.p, nlu.Parsed{Intent: "taxi", Score: 0.6, Norm: "zorglub", Aided: aided})
			if d.Hear(d.p, say); cleared(d.last()) != yes {
				t.Errorf("%q, aided %t: ATC said %q", say, aided, d.last())
			}
		}
	}
}

// The commands of a wingman or of the aircraft do not answer ATC.
func TestCommandsKeepQuestion(t *testing.T) {
	for _, say := range []string{"two cancel attack", "abort mission", "cancel autopilot"} {
		d := newDoubting(true)
		d.confirm(d.p, nlu.Parsed{Intent: "taxi", Score: 0.6, Norm: "zorglub"})
		if by := d.Concerns(d.p, say, nil, true); by != "" {
			t.Errorf("%q is taken by ATC: %s", say, by)
		}
	}
}

// What was said before the end of the question answers something else. If the pilot talked over it, ATC asks again.
func TestEarlyYes(t *testing.T) {
	for _, aided := range []bool{false, true} {
		for name, c := range map[string]struct {
			began time.Duration // after the start of the question, which lasts two seconds
			want  string
		}{
			"before": {-time.Second, "confirm taxi"}, "during": {time.Second, "confirm taxi"}, "after": {3 * time.Second, "holding point"},
		} {
			d := newDoubting(true)
			d.Out = func(_ *model.Pilot, s string) { d.said = append(d.said, s) }
			d.confirm(d.p, nlu.Parsed{Intent: "taxi", Score: 0.6, Norm: "zorglub", Aided: aided})
			at := d.now
			d.p.Airing(d.p.Msgs, at)
			d.p.Aired(d.p.Msgs, at.Add(2*time.Second))
			d.now, d.Began = at.Add(4*time.Second), at.Add(c.began)
			if d.Hear(d.p, "affirm"); !strings.Contains(d.last(), c.want) {
				t.Errorf("%s, aided %t: ATC said %q", name, aided, d.said)
			}
		}
	}
	d := newDoubting(true) // queued: the pilot has not heard it yet
	d.Out = func(_ *model.Pilot, s string) { d.said = append(d.said, s) }
	d.confirm(d.p, nlu.Parsed{Intent: "taxi", Score: 0.6, Norm: "zorglub"})
	d.Began = d.now
	if d.Hear(d.p, "affirm"); len(d.said) != 1 || d.p.Confirm == nil {
		t.Errorf("ATC said %q", d.said)
	}
}

// A phrase learned on the ground does nothing in flight, and the other way round.
func TestLearnedElsewhere(t *testing.T) {
	old := nlu.Learned
	nlu.Learned = &nlu.Lessons{Mine: map[string]*nlu.Lesson{}, Common: map[string]string{}, Own: true}
	t.Cleanup(func() { nlu.Learned = old })
	nlu.Learned.Teach("", "zorglub gloubi", "taxi", "", "", 2)
	nlu.Learned.Teach("", "gloubi zorglub", "downwind", "", "", 2)
	nlu.Learned.Teach("", "zorglub once", "taxi", "", "", 1)
	ground, air := newDoubting(true), newDoubting(false)
	ground.Doubt, air.Doubt = nil, nil
	if air.Hear(air.p, "Colt 1-1, zorglub gloubi"); cleared(air.last()) || strings.Contains(air.last(), "taxi") {
		t.Errorf("in flight, ATC said %q", air.last())
	}
	if q := ground.Hear(ground.p, "Colt 1-1, gloubi zorglub"); q.Intent == "downwind" {
		t.Errorf("on the ground, ATC said %q", ground.last())
	}
	// Confirmed once only: the pilot says it, and nobody else on board.
	if ground.Hear(ground.p, "Colt 1-1, zorglub once"); !strings.Contains(ground.last(), "confirm taxi") || !ground.p.Confirm.Aided {
		t.Fatalf("ATC said %q", ground.last())
	}
	ground.ByCrew = true
	if ground.Hear(ground.p, "affirm"); cleared(ground.last()) {
		t.Errorf("the crew confirms: %q", ground.last())
	}
	ground.ByCrew = false
	if ground.Hear(ground.p, "affirm"); !cleared(ground.last()) {
		t.Errorf("the pilot confirms: %q", ground.last())
	}
}

// The phrases confirmed are kept by the next session. If they make no sense any more, ATC asks its own question
// and nobody else.
func TestAgreedKept(t *testing.T) {
	d := newDoubting(true)
	d.Hear(d.p, unclearTaxi)
	d.Settle(d.doubts[0], "taxi")
	d.Hear(d.p, "affirm")
	next := func(ground bool) *doubting {
		n := newDoubting(ground)
		n.Agreed = d.Engine.Renew().Agreed
		n.Hear(n.p, unclearTaxi)
		return n
	}
	if n := next(true); len(n.doubts) != 0 || n.last() != "Colt 1-1, confirm taxi." {
		t.Errorf("on the ground: %d doubts, ATC said %q", len(n.doubts), n.said)
	}
	if n := next(false); len(n.doubts) != 0 || n.last() == "" || strings.Contains(n.last(), "taxi") {
		t.Errorf("in flight: %d doubts, ATC said %q", len(n.doubts), n.said)
	}
}

// What another program has understood is used, but never to lose an emergency or a refusal, nor for a value.
func TestReading(t *testing.T) {
	const hold, asks = "holding point", "confirm taxi"
	for _, c := range []struct {
		say    string
		read   desk.Reading
		asked  bool // ATC waits for "confirm taxi"
		flying bool
		set    func(d *doubting)
		want   string
		never  string
	}{
		{say: "let's get this thing rolling", read: desk.Reading{Act: nlu.Request, Intent: "taxi", Sure: true}, want: hold},
		{say: "let's get this thing rolling", read: desk.Reading{Act: nlu.Request, Intent: "taxi"}, want: asks},
		{say: "let's not get this thing rolling", read: desk.Reading{Act: nlu.Request, Intent: "taxi", Sure: true}, want: asks},
		{say: "we cannot taxi", read: desk.Reading{Act: nlu.Request, Intent: "taxi", Sure: true}, want: asks},
		{say: "let's get this thing rolling", read: desk.Reading{Act: nlu.Request, Intent: "taxi", Sure: true}, flying: true, never: "taxi"},
		{say: "let's get this thing rolling", read: desk.Reading{Act: nlu.Request, Intent: "self destruct", Sure: true}, never: hold},
		{say: "let's get this thing rolling", read: desk.Reading{Act: nlu.Question, Intent: "taxi", Sure: true}, want: asks},
		{say: "request taxi", read: desk.Reading{}, want: asks},
		{say: "request taxi", read: desk.Reading{Act: "nonsense", Intent: "taxi", Sure: true}, want: asks},
		{say: "what do you read down there for the pressure", read: desk.Reading{Act: nlu.Question, Intent: "altimeter", Sure: true}, want: "pressure"},
		{say: "it is getting hot in here, flames everywhere", read: desk.Reading{Act: nlu.Emergency, Sure: true}, want: "roger mayday"},
		{say: "mayday, engine fire", read: desk.Reading{Act: nlu.Request, Intent: "taxi", Sure: true}, want: "roger mayday"},
		{say: "both engines down", read: desk.Reading{Act: nlu.Refusal}, want: "roger mayday"},
		{say: "on laisse tomber", read: desk.Reading{Act: nlu.Refusal, Sure: true}, asked: true, want: "say your request"},
		{say: "no way", read: desk.Reading{Act: nlu.Refusal, Sure: true}, never: "taxi"},
		{say: "you bet", read: desk.Reading{Act: nlu.Answer, Sure: true}, asked: true, want: hold},
		{say: "you bet", read: desk.Reading{Act: nlu.Answer, Sure: true}, never: hold},
		{say: "we cannot taxi", read: desk.Reading{Act: nlu.Answer, Sure: true}, asked: true, never: hold},
		{say: "you bet", read: desk.Reading{Act: nlu.Answer, Sure: true}, asked: true, set: func(d *doubting) { d.ByCrew = true }, want: asks},
		{say: "you bet", read: desk.Reading{Act: nlu.Answer, Sure: true}, asked: true, set: func(d *doubting) { d.Began = d.now.Add(-time.Minute) }, want: asks},
	} {
		d := newDoubting(!c.flying)
		if c.asked {
			d.confirm(d.p, nlu.Parsed{Intent: "taxi", Score: 0.6, Norm: "zorglub", Aided: true})
		}
		if c.set != nil {
			c.set(d)
		}
		d.Read = &c.read
		d.Hear(d.p, "Colt 1-1, "+c.say)
		if !strings.Contains(d.last(), c.want) || c.never != "" && strings.Contains(d.last(), c.never) || len(d.doubts) != 0 {
			t.Errorf("%q read as %+v, asked %t: ATC said %q, %d doubts", c.say, c.read, c.asked, d.said, len(d.doubts))
		}
	}
}

// The values come from the words, and a readback goes through the same checks.
func TestReadingValues(t *testing.T) {
	d := newDoubting(true)
	d.Read = &desk.Reading{Act: nlu.Request, Intent: "taxi", Sure: true}
	if d.Hear(d.p, "Colt 1-1, let's get this thing rolling for runway 31"); !strings.Contains(d.last(), "runway 31") {
		t.Errorf("ATC said %q", d.last())
	}
	d.Read = &desk.Reading{Act: nlu.Readback, Sure: true}
	d.now = d.now.Add(5 * time.Second)
	if d.Hear(d.p, "holding point runway 13, Colt 1-1"); !strings.Contains(d.last(), "negative, runway 31") {
		t.Errorf("a wrong runway: ATC said %q", d.last())
	}
	d.now = d.now.Add(5 * time.Second)
	n := len(d.said)
	if d.Hear(d.p, "holding runway 31 squawk whatever, Colt 1-1"); len(d.said) != n {
		t.Errorf("a readback: ATC said %q", d.last())
	}
}

// Where a request makes sense.
func TestFits(t *testing.T) {
	ground, air := newDoubting(true), newDoubting(false)
	if !ground.fits(ground.p, "taxi") || air.fits(air.p, "taxi") || ground.fits(ground.p, "downwind") || !air.fits(air.p, "downwind") || !air.fits(air.p, "wind") {
		t.Error("taxi, downwind and wind")
	}
	ground.Tr.Own = (*traffic.Track)(nil)
	if !ground.fits(ground.p, "downwind") || !slices.Contains(ground.choices(ground.p), "taxi") {
		t.Error("nothing is refused when the position is unknown")
	}
}
