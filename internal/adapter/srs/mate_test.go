package srs

import "testing"

// What an Ogma announces is read by the others, whatever their version: an older one stops
// before the last field, and does not send it.
func TestLinkHelicopter(t *testing.T) {
	text := LinkText("0.40.0", RoleReady, "New helo", "Bob", "12")
	for _, x := range []struct {
		text, plans string
		heli        bool
	}{
		{text, "", false},
		{text + "|a,b", "a,b", false}, // as an older Ogma sends it
		{LinkMore(text, "a,b", false), "a,b", false},
		{LinkMore(text, "", true), "", true},
		{LinkMore(text, "a,b", true), "a,b", true},
	} {
		p := &Peer{ClientGuid: "g", RadioInfo: &Info{Unit: x.text}}
		m, ok := parseMate(p)
		if !ok || m.Typ != "New helo" || m.Pilot != "Bob" || m.ID != "12" || m.Plans != x.plans || m.Heli != x.heli {
			t.Errorf("%q: %+v", x.text, m)
		}
	}
	if LinkMore(text, "", false) != text {
		t.Error("an empty field is sent")
	}
}
