package srs

import (
	"strings"
	"testing"
	"time"
)

func TestGroupCode(t *testing.T) {
	for in, want := range map[string]string{"abcde fghij": "ABCDE-FGHIJ", "ABCDE-FGHIJ": "ABCDE-FGHIJ", " a|b\"c ": "ABC", "": ""} {
		if g := GroupCode(in); g != want {
			t.Errorf("%q : %q", in, g)
		}
	}
	a, _ := NewGroup("abcde-fghij")
	b, _ := NewGroup("ABCDEFGHIJ")
	c, _ := NewGroup("ABCDEFGHIK")
	u := a.Lock("moi", GroupState{Pilot: "Bob"})
	if st, ok := b.Open("moi", u); !ok || st.Pilot != "Bob" {
		t.Error("same code refused")
	}
	if _, ok := b.Open("autre", u); ok {
		t.Error("announcement copied by another connection accepted")
	}
	if _, ok := c.Open("moi", u); ok || strings.Contains(u, "Bob") {
		t.Error("readable without the code")
	}
	for _, x := range []string{"", GroupTag + "|1|", GroupTag + "|1|%%", GroupTag + "|2|" + u, u[:len(u)-5]} {
		if _, ok := a.Open("moi", x); ok {
			t.Error("accepted:", x)
		}
	}
}

// In Shared mode, the Ogma of the game host goes first, unless a person is controlling.
func TestHostLeads(t *testing.T) {
	now := time.Unix(1e9, 0)
	run := func(n int, vs map[string]*Election) (lead string) {
		for range n {
			now = now.Add(time.Second)
			role := map[string]string{}
			for id, v := range vs {
				role[id] = v.Role
			}
			for id, v := range vs {
				var l []Mate
				for o, r := range role {
					if o != id && r != "" {
						l = append(l, Mate{Guid: o, Role: r})
					}
				}
				v.Step(id, true, true, l, false, now)
			}
		}
		for id, v := range vs {
			if v.Role == RoleATC {
				lead += id
			}
		}
		return
	}
	vs := map[string]*Election{"a": {}, "b": {}}
	if x := run(15, vs); x != "a" {
		t.Fatal(x)
	}
	vs["b"].Host = true
	if x := run(15, vs); x != "b" {
		t.Error("host:", x)
	}
	vs["a"].Want = true
	if x := run(15, vs); x != "a" {
		t.Error("person:", x)
	}
	if x := run(30, vs); x != "a" {
		t.Error("the person loses control:", x)
	}
	vs["a"].Want = false
	if x := run(15, vs); x != "b" {
		t.Error("back to the host:", x)
	}
}
