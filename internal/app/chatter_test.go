package app

import (
	"fmt"
	"testing"
	"time"

	"ogma/internal/adapter/srs"
	"ogma/internal/app/core"
	"ogma/internal/app/multi"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/station"
	"ogma/internal/testkit/simkit"
)

// Shared mode: one phrase at a time, on the right frequency, and players come first.
func TestAirTalk(t *testing.T) {
	r := simkit.NewRig(t, "parking")
	r.S.Scenario("final")
	now := time.Now()
	r.E.Now = func() time.Time { return now }
	a := emptyApp()
	a.E = r.E
	a.Cfg = core.Defaults()
	a.Player = "Moi"
	n := &srs.Net{Stop: make(chan struct{}), Queue: map[float64]chan func(){}}
	s := &multi.Shared{A: a.Sharing, Net: n, Seats: map[string]*multi.Seat{}, Vote: srs.Election{Role: srs.RoleATC}}
	a.Sharing.Sh = s
	k := &model.Talk{F: r.E.F, Svc: station.Tower, At: now, Lines: []model.Line{{Who: "x", Text: "un"}, {Who: "y", Text: "deux"}}}
	s.Talks = []*model.Talk{k}
	p := r.E.Pilots["own"]
	p.Svc, p.LastAt = station.Tower, now
	s.AirTalk(now)
	if len(k.Lines) != 2 {
		t.Fatal("talks over the player")
	}
	now = now.Add(10 * time.Second)
	s.AirTalk(now)
	if s.AirTalk(now); len(k.Lines) != 1 {
		t.Fatal("pacing:", len(k.Lines))
	}
	now = now.Add(5 * time.Second)
	if s.AirTalk(now); len(k.Lines) != 0 {
		t.Fatal("rest lost")
	}
	// With friends: the message goes to everyone, on the position's frequency.
	s.Grp = &srs.Friends{}
	s.Talks = []*model.Talk{{F: r.E.F, Svc: station.Ground, At: now, Lines: []model.Line{{Who: "Batumi Ground", Text: "Jedi 1-1, taxi", Voice: 3}}}}
	s.AirTalk(now)
	if len(s.Grp.Out) != 1 || fmt.Sprint(s.Grp.Out[0].F) != fmt.Sprint(r.E.F.Freqs(station.Ground)) {
		t.Error("group:", s.Grp.Out)
	}
}
