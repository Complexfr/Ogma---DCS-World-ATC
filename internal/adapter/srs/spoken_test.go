package srs

import (
	"testing"
	"time"

	"ogma/internal/config"
)

// The last messages of a player are kept for a while, even if the player has left, then forgotten.
func TestSpoken(t *testing.T) {
	now := time.Now()
	old := Spoken{From: now.Add(-3 * config.Bridge.Slow), To: now.Add(-2 * config.Bridge.Slow), Over: true}
	last := Spoken{From: now.Add(-3 * time.Second), To: now.Add(-time.Second), Over: true}
	n := &Net{past: map[string][]Spoken{"a": {old, last}, "b": {old}}, rx: map[string]*rxTalk{"a": {at: now, last: now, on: []Tuning{{Hz: 251e6}}}}}
	n.forget(now.Add(-config.Bridge.Slow))
	if l := n.Spoke("a"); len(l) != 2 || !l[0].From.Equal(last.From) || !l[0].Over || l[1].Over || len(l[1].On) != 1 {
		t.Errorf("%+v", l)
	}
	if len(n.past) != 1 || len(n.Spoke("b")) != 0 {
		t.Errorf("a player who has left is still kept: %+v", n.past)
	}
}
