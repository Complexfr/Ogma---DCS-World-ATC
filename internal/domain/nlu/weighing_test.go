package nlu

import (
	"slices"
	"testing"
)

func TestWeigh(t *testing.T) {
	for _, c := range []struct {
		said, intent string
		act          Act
		clear        bool
	}{
		{"request taxi runway 31", "taxi", Request, true},
		{"10 miles north inbound for landing", "inbound", Request, true}, // two requests explain each other
		{"cannot taxi", "taxi", Request, false},
		{"cancel the taxi cleared", "taxi", Request, false},
		{"taxi after the hornet", "taxi", Request, false},
		{"request taxi zorglub", "taxi", Request, false}, // a word nobody foresaw
		{"cannot see the field", "heading", Question, true},
		{"mayday unable to land", "unable", Emergency, true},
		{"request simulated engine failure", "sfo", Request, true}, // an exercise
		{"unable", "unable", Refusal, true},
	} {
		if w := Weigh(Parsed{Norm: c.said, Intent: c.intent}); w.Act != c.act || w.Clear() != c.clear {
			t.Errorf("%q: %s, clear %t (left %q), want %s, %t", c.said, w.Act, w.Clear(), w.Left, c.act, c.clear)
		}
	}
}

// What a rule skips is not explained: "cancel ... takeoff" has not read the middle.
func TestWeighGaps(t *testing.T) {
	got := Weigh(Parsed{Norm: "request unless told otherwise direct point_lake speed", Intent: "speed"}).Left
	if !slices.Equal(got, []string{"unless", "told", "otherwise"}) {
		t.Errorf("left %q", got)
	}
}

func TestSaysYes(t *testing.T) {
	for said, want := range map[string]bool{
		"affirm": true, "yes please": true, "that is correct": true, "affirm request taxi": true, "confirm taxi": true,
		"is that correct": false, "confirm altimeter": false, "yes but not now": false, "correct that to startup": false,
		"roger": false, "can you confirm": false, "affirm your last": false, "": false,
	} {
		if got := SaysYes(Parsed{Norm: said}, "taxi"); got != want {
			t.Errorf("%q: %t, want %t", said, got, want)
		}
	}
}
