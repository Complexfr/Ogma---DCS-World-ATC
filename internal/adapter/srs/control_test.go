package srs

import (
	"testing"
	"time"
)

// A person who takes a position also takes control on the server.
func TestElectionWant(t *testing.T) {
	now := time.Now()
	a, b := Election{}, Election{}
	la := func() []Mate { return []Mate{{Guid: "b", Role: b.Role}} }
	lb := func() []Mate { return []Mate{{Guid: "a", Role: a.Role}} }
	run := func(sec int) {
		for range sec {
			now = now.Add(time.Second)
			a.Step("a", true, true, la(), false, now)
			b.Step("b", true, true, lb(), false, now)
		}
	}
	run(10)
	if a.Role != RoleATC || b.Role == RoleATC {
		t.Fatalf("start: %s %s", a.Role, b.Role)
	}
	b.Want = true
	run(10)
	if b.Role != RoleATC || a.Role != RoleReady {
		t.Errorf("the person is not in control: %s %s", a.Role, b.Role)
	}
	run(60)
	if b.Role != RoleATC {
		t.Error("control lost")
	}
	a.Want = true // two controllers: the first one keeps control
	run(30)
	if b.Role != RoleATC || a.Role == RoleATC {
		t.Errorf("two controllers: %s %s", a.Role, b.Role)
	}
}
