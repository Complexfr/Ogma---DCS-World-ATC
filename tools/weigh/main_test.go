package main

import (
	"testing"

	"ogma/internal/domain/nlu"
)

// Each message of unwanted.txt has a kind that is known, and the two sets of the test suite share nothing.
func TestFiles(t *testing.T) {
	l, err := lines("unwanted.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range l {
		if len(x) != 3 || x[1] != "none" && x[1] != "emergency" && x[1] != "no" && x[1] != "yes" {
			t.Errorf("not understood: %q", x)
		}
	}
	tuned := map[string]bool{}
	for i, file := range []string{"carried-tuned.txt", "carried-held.txt"} {
		l, err := lines(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range l {
			if i == 0 {
				tuned[x[2]] = true
			} else if tuned[x[2]] {
				t.Errorf("in both sets: %q", x[2])
			}
		}
	}
}

func TestWrong(t *testing.T) {
	if now, then := wrong("none", "hold", "unable takeoff"); !now || then {
		t.Errorf("a refusal: carried out today %t, after %t", now, then)
	}
	if now, then := wrong("yes", "start", "affirm"); now || then {
		t.Errorf("a yes refused: today %t, after %t", now, then)
	}
	var c count
	c.add(hear("start", "request taxi", false), "request taxi", false)
	c.add(nlu.Parsed{Intent: "taxi", Norm: "request taxi unless told otherwise"}, "", false)
	if c.requests != 2 || c.asked != 1 {
		t.Errorf("%+v", c)
	}
}
