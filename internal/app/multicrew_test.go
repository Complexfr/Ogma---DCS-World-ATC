package app

import (
	"slices"
	"strings"
	"testing"
	"time"

	"ogma/internal/adapter/srs"
	"ogma/internal/adapter/voice"
	"ogma/internal/app/core"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
	"ogma/internal/testkit"
)

func TestCrewShared(t *testing.T) {
	srv := testkit.NewFakeSRS(t)
	peer := func(name string, unit uint32, seat int, f float64) *srs.Peer {
		p := &srs.Peer{ClientGuid: "g-" + name, Name: name, Seat: seat, Coalition: 2, RadioInfo: &srs.Info{UnitID: unit, Unit: "C-130J-30", Radios: []srs.Radio{{Freq: f * 1e6}}}}
		srv.Join(p)
		return p
	}
	gnd := geo.Batumi.Freqs(station.Ground)[0]
	al, bob, cid := peer("Viper 1-1 | Al", 50, 0, gnd), peer("Bob", 50, 1, gnd), peer("Cid", 51, 0, gnd)
	me, dan := peer("Complex", 42, 1, gnd), peer("Dan", 42, 0, gnd)
	a := newApp(t.TempDir())
	a.Rec = &voice.Recognizer{}
	a.Cfg.Shared, a.Cfg.SrsAddr, a.Cfg.Source, a.Cfg.RealFreq, a.Cfg.Field = true, srv.Addr, "dcs", true, "Batumi"
	a.Player, a.OwnID, a.E.Slips = "Complex", "42", false
	a.Mu.Lock()
	a.Sharing.SetShared()
	s := a.Sharing.Sh
	a.Mu.Unlock()
	defer func() { a.Mu.Lock(); a.Cfg.Shared = false; a.Sharing.SetShared(); a.Mu.Unlock() }()
	for range 50 {
		if time.Sleep(100 * time.Millisecond); len(s.Net.Peers()) == 5 {
			break
		}
	}
	world := func() {
		now := time.Now()
		for i, id := range []string{"42", "50", "51"} {
			lat, lon := geo.Batumi.Geo(geo.Batumi.Parking.Add(geo.Vec{X: float64(i) * 80, Y: 0}))
			o := traffic.Obs{ID: id, Type: "C-130J-30", Lat: lat, Lon: lon, AltM: 10, AGLm: 1, Pilot: []string{"Complex", "Viper 1-1 | Al", "Cid"}[i]}
			if i == 0 {
				a.E.Tr.SetOwn(o, now)
			} else {
				a.E.Tr.Put(o, now)
			}
			o.ID = "x" + id
			s.Put(o, now, false)
		}
		if i := len(s.Seats); i > 0 {
			o := traffic.Obs{ID: "tac", Type: "C-130J-30", Pilot: "Dan", AltM: 10, AGLm: 1} // the same aircraft as seen by Tacview
			o.Lat, o.Lon = geo.Batumi.Geo(geo.Batumi.Parking.Add(geo.Vec{X: 30, Y: 0}))
			a.E.Tr.Put(o, now)
		}
	}
	a.Mu.Lock()
	s.Vote.Role = srs.RoleATC
	s.Begin(false)
	world()
	a.Mu.Unlock()
	last := func(who string) string {
		for _, l := range slices.Backward(a.Log) {
			if l.Who == who {
				return l.Text + " / " + l.Note
			}
		}
		return ""
	}
	say := func(p *srs.Peer, text string) string {
		s.Message(*p, text, "essai", []float64{gnd}, srs.Tuning{Hz: gnd * 1e6}, "", nil)
		a.Mu.Lock()
		defer a.Mu.Unlock()
		return last("atc")
	}
	// The copilot speaks first: the callsign comes from the pilot.
	if r := say(bob, "Batumi Ground, Viper 1-1, request taxi"); !strings.Contains(strings.ToLower(r), "viper 1-1") || !strings.Contains(r, "taxi") {
		t.Error(r)
	}
	a.Mu.Lock()
	x := s.Seats[s.Key(*al)]
	if x == nil || len(s.Seats) != 1 || x != s.Seat(*al) || x.Eng.Tr.Own == nil {
		t.Fatalf("seats %d", len(s.Seats))
	}
	if x.Eng.Pilots["own"].Pending == "" && x.Eng.Pilots["own"].Want == nil {
		t.Log("nothing to read back")
	}
	n := len(x.Eng.Tr.List())
	if n != 2 {
		t.Error("traffic seen by the crew:", n)
	}
	a.Mu.Unlock()
	// The pilot reads back; the other aircraft keeps its own seat.
	say(al, "Taxi to runway 13, Viper 1-1")
	say(cid, "Batumi Ground, Cid, radio check")
	a.Mu.Lock()
	if len(s.Seats) != 2 || s.Seat(*cid) == x {
		t.Error("seats", len(s.Seats))
	}
	for _, l := range a.Log {
		if strings.Contains(l.Text, "read back") {
			t.Error("readback refused:", l.Text)
		}
	}
	a.Mu.Unlock()
	// Dan is in the host's aircraft, under another name.
	if r := say(dan, "Batumi Ground, Colt 1-1, radio check"); !strings.Contains(r, "Colt 1-1") {
		t.Error(r)
	}
	a.Mu.Lock()
	defer a.Mu.Unlock()
	h := s.HostSeat()
	if len(s.Seats) != 3 || !h.Host || s.Seat(*dan) != h || s.Seat(*me) != h || !strings.Contains(last("joueur"), "Dan") || last("moi") != "" {
		t.Error("host:", len(s.Seats), last("joueur"), last("moi"))
	}
	world()
	s.CrewTick(s.Peers(), time.Now())
	if l := a.E.Tr.List(); len(l) != 2 {
		t.Error("the host's aircraft is seen as another one:", len(l))
	}
	if !strings.Contains(x.Eng.Pilots["own"].Accepted(), "|bob") && !strings.Contains(strings.ToLower(x.Eng.Pilots["own"].Accepted()), "bob") {
		t.Error("accepted names:", x.Eng.Pilots["own"].Accepted())
	}
	// The pilot changes aircraft: Bob keeps the conversation, Al opens a new one.
	peers := []srs.Peer{*bob, *cid, *me, *dan}
	moved := *al
	moved.RadioInfo = &srs.Info{UnitID: 60, Radios: al.RadioInfo.Radios}
	s.CrewTick(append(peers, moved), time.Now())
	if s.Seats[s.Base(*bob)] != x || s.Seats[s.Key(moved)] != nil || x.Unit != 50 || len(x.Mates) != 0 {
		t.Errorf("handover to the copilot: %v %d %d", s.Seats[s.Base(*bob)] == x, x.Unit, len(x.Mates))
	}
	// Al gets back on board.
	s.CrewTick(append(peers, *al), time.Now())
	if s.Seats[s.Key(*al)] != x || len(x.Mates) != 1 {
		t.Error("back on board")
	}
	// Bob leaves alone in another aircraft, then quits.
	away := *bob
	away.RadioInfo = &srs.Info{UnitID: 0}
	s.CrewTick([]srs.Peer{*al, *cid, away, *me, *dan}, time.Now())
	if s.Seats[s.Key(*al)] != x || len(x.Mates) != 0 {
		t.Error("copilot leaving")
	}
}

func TestCrewGroup(t *testing.T) {
	a := newApp(t.TempDir())
	a.Syn, a.Rec, a.Speech = &voice.Synth{}, &voice.Recognizer{}, make(chan core.Speech, 50)
	srv := testkit.NewFakeSRS(t)
	a.Cfg.Shared, a.Cfg.Group, a.Cfg.SrsAddr, a.Cfg.Source, a.Cfg.RealFreq, a.Cfg.Field = true, true, srv.Addr, "dcs", true, "Batumi"
	a.Cfg.GroupCode, a.Player, a.OwnID, a.E.Slips = "ABCDE-FGHIJ", "Moi", "42", false
	a.Mu.Lock()
	defer a.Mu.Unlock()
	a.Sharing.SetShared()
	s := a.Sharing.Sh
	defer func() { a.Cfg.Shared = false; a.Sharing.SetShared() }()
	s.Vote.Role = srs.RoleATC
	gnd := geo.Batumi.Freqs(station.Ground)[0]
	now := time.Now()
	lat, lon := geo.Batumi.Geo(geo.Batumi.Parking)
	a.Sets, a.RadiosAt = []srs.CockpitRadio{{Name: "C", MHz: gnd, On: true}}, now
	a.E.Tr.SetOwn(traffic.Obs{ID: "42", Type: "C-130J-30", Pilot: "Moi", Lat: lat, Lon: lon, AltM: 10, AGLm: 1}, now)
	s.Begin(false)
	s.GroupTick(now)
	friend := func(name, id string) *srs.GroupPeer {
		p := &srs.GroupPeer{At: now, St: srs.GroupState{Pilot: name, ID: id, Type: "C-130J-30", F: []float64{gnd}}}
		s.Grp.Got["g-"+name] = p
		return p
	}
	al, bob, dan := friend("Al", "50"), friend("Bob", "50"), friend("Dan", "42")
	hear := func(p *srs.GroupPeer, text string) srs.GroupMsg {
		s.Grp.Out = nil
		s.GroupHear("g-"+p.Name(), p, srs.GroupMsg{T: srs.SaidPilot, To: s.Net.LinkGuid(), Text: text, F: []float64{gnd}, On: true})
		for _, m := range s.Grp.Out {
			if m.T == srs.SaidATC {
				return m
			}
		}
		return srs.GroupMsg{}
	}
	if m := hear(al, "Batumi Ground, Al, radio check"); m.To != "g-Al" || !slices.Equal(m.Crew, []string{"g-Bob"}) {
		t.Errorf("%+v", m)
	}
	if m := hear(bob, "Batumi Ground, Al, radio check"); m.To != "g-Al" || !slices.Equal(m.Crew, []string{"g-Bob"}) {
		t.Errorf("%+v", m)
	}
	if m := hear(dan, "Batumi Ground, Colt 1-1, radio check"); m.To != "" || !slices.Equal(m.Crew, []string{"g-Dan"}) || !strings.Contains(m.Text, "Colt 1-1") {
		t.Errorf("%+v", m)
	}
	if len(s.Seats) != 2 {
		t.Error("seats", len(s.Seats))
	}
}

func TestCrewAboard(t *testing.T) {
	a := newApp(t.TempDir())
	now := time.Now()
	lat, lon := geo.Batumi.Geo(geo.Batumi.Parking)
	o := traffic.Obs{ID: "1", Type: "F-14B", Pilot: "Moi", Lat: lat, Lon: lon, AltM: 10, AGLm: 1}
	a.E.Tr.SetOwn(o, now)
	o.ID, o.Pilot = "2", "Bob"
	a.E.Tr.Put(o, now)
	if len(a.E.Tr.List()) != 1 {
		t.Error("two aircraft expected")
	}
	a.Sharing.OnCrew([]string{"Bob", ""})
	if len(a.E.Tr.List()) != 0 {
		t.Error("my aircraft is seen as another one")
	}
	if a.Sharing.OnCrew(nil); len(a.E.Tr.List()) != 1 {
		t.Error("Bob got out")
	}
}
