package app

import (
	"slices"
	"strings"
	"testing"
	"time"

	"ogma/internal/adapter/srs"
	"ogma/internal/adapter/voice"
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
	a.rec = &voice.Recognizer{}
	a.cfg.Shared, a.cfg.SrsAddr, a.cfg.Source, a.cfg.RealFreq, a.cfg.Field = true, srv.Addr, "dcs", true, "Batumi"
	a.player, a.ownID, a.e.Slips = "Complex", "42", false
	a.mu.Lock()
	a.setShared()
	s := a.sh
	a.mu.Unlock()
	defer func() { a.mu.Lock(); a.cfg.Shared = false; a.setShared(); a.mu.Unlock() }()
	for range 50 {
		if time.Sleep(100 * time.Millisecond); len(s.net.Peers()) == 5 {
			break
		}
	}
	world := func() {
		now := time.Now()
		for i, id := range []string{"42", "50", "51"} {
			lat, lon := geo.Batumi.Geo(geo.Batumi.Parking.Add(geo.Vec{X: float64(i) * 80, Y: 0}))
			o := traffic.Obs{ID: id, Type: "C-130J-30", Lat: lat, Lon: lon, AltM: 10, AGLm: 1, Pilot: []string{"Complex", "Viper 1-1 | Al", "Cid"}[i]}
			if i == 0 {
				a.e.Tr.SetOwn(o, now)
			} else {
				a.e.Tr.Put(o, now)
			}
			o.ID = "x" + id
			s.put(o, now, false)
		}
		if i := len(s.seats); i > 0 {
			o := traffic.Obs{ID: "tac", Type: "C-130J-30", Pilot: "Dan", AltM: 10, AGLm: 1} // the same aircraft as seen by Tacview
			o.Lat, o.Lon = geo.Batumi.Geo(geo.Batumi.Parking.Add(geo.Vec{X: 30, Y: 0}))
			a.e.Tr.Put(o, now)
		}
	}
	a.mu.Lock()
	s.vote.Role = srs.RoleATC
	s.begin(false)
	world()
	a.mu.Unlock()
	last := func(who string) string {
		for _, l := range slices.Backward(a.log) {
			if l.Who == who {
				return l.Text + " / " + l.Note
			}
		}
		return ""
	}
	say := func(p *srs.Peer, text string) string {
		s.message(*p, text, "essai", []float64{gnd}, srs.Tuning{Hz: gnd * 1e6}, "", nil)
		a.mu.Lock()
		defer a.mu.Unlock()
		return last("atc")
	}
	// The copilot speaks first: the callsign comes from the pilot.
	if r := say(bob, "Batumi Ground, Viper 1-1, request taxi"); !strings.Contains(strings.ToLower(r), "viper 1-1") || !strings.Contains(r, "taxi") {
		t.Error(r)
	}
	a.mu.Lock()
	x := s.seats[s.key(*al)]
	if x == nil || len(s.seats) != 1 || x != s.seat(*al) || x.eng.Tr.Own == nil {
		t.Fatalf("seats %d", len(s.seats))
	}
	if x.eng.Pilots["own"].Pending == "" && x.eng.Pilots["own"].Want == nil {
		t.Log("nothing to read back")
	}
	n := len(x.eng.Tr.List())
	if n != 2 {
		t.Error("traffic seen by the crew:", n)
	}
	a.mu.Unlock()
	// The pilot reads back; the other aircraft keeps its own seat.
	say(al, "Taxi to runway 13, Viper 1-1")
	say(cid, "Batumi Ground, Cid, radio check")
	a.mu.Lock()
	if len(s.seats) != 2 || s.seat(*cid) == x {
		t.Error("seats", len(s.seats))
	}
	for _, l := range a.log {
		if strings.Contains(l.Text, "read back") {
			t.Error("readback refused:", l.Text)
		}
	}
	a.mu.Unlock()
	// Dan is in the host's aircraft, under another name.
	if r := say(dan, "Batumi Ground, Colt 1-1, radio check"); !strings.Contains(r, "Colt 1-1") {
		t.Error(r)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	h := s.hostSeat()
	if len(s.seats) != 3 || !h.host || s.seat(*dan) != h || s.seat(*me) != h || !strings.Contains(last("joueur"), "Dan") || last("moi") != "" {
		t.Error("host:", len(s.seats), last("joueur"), last("moi"))
	}
	world()
	s.crewTick(s.peers(), time.Now())
	if l := a.e.Tr.List(); len(l) != 2 {
		t.Error("the host's aircraft is seen as another one:", len(l))
	}
	if !strings.Contains(x.eng.Pilots["own"].Accepted(), "|bob") && !strings.Contains(strings.ToLower(x.eng.Pilots["own"].Accepted()), "bob") {
		t.Error("accepted names:", x.eng.Pilots["own"].Accepted())
	}
	// The pilot changes aircraft: Bob keeps the conversation, Al opens a new one.
	peers := []srs.Peer{*bob, *cid, *me, *dan}
	moved := *al
	moved.RadioInfo = &srs.Info{UnitID: 60, Radios: al.RadioInfo.Radios}
	s.crewTick(append(peers, moved), time.Now())
	if s.seats[s.base(*bob)] != x || s.seats[s.key(moved)] != nil || x.unit != 50 || len(x.mates) != 0 {
		t.Errorf("handover to the copilot: %v %d %d", s.seats[s.base(*bob)] == x, x.unit, len(x.mates))
	}
	// Al gets back on board.
	s.crewTick(append(peers, *al), time.Now())
	if s.seats[s.key(*al)] != x || len(x.mates) != 1 {
		t.Error("back on board")
	}
	// Bob leaves alone in another aircraft, then quits.
	away := *bob
	away.RadioInfo = &srs.Info{UnitID: 0}
	s.crewTick([]srs.Peer{*al, *cid, away, *me, *dan}, time.Now())
	if s.seats[s.key(*al)] != x || len(x.mates) != 0 {
		t.Error("copilot leaving")
	}
}

func TestCrewGroup(t *testing.T) {
	a := newApp(t.TempDir())
	a.syn, a.rec, a.speech = &voice.Synth{}, &voice.Recognizer{}, make(chan speech, 50)
	srv := testkit.NewFakeSRS(t)
	a.cfg.Shared, a.cfg.Group, a.cfg.SrsAddr, a.cfg.Source, a.cfg.RealFreq, a.cfg.Field = true, true, srv.Addr, "dcs", true, "Batumi"
	a.cfg.GroupCode, a.player, a.ownID, a.e.Slips = "ABCDE-FGHIJ", "Moi", "42", false
	a.mu.Lock()
	defer a.mu.Unlock()
	a.setShared()
	s := a.sh
	defer func() { a.cfg.Shared = false; a.setShared() }()
	s.vote.Role = srs.RoleATC
	gnd := geo.Batumi.Freqs(station.Ground)[0]
	now := time.Now()
	lat, lon := geo.Batumi.Geo(geo.Batumi.Parking)
	a.radios, a.radiosAt = []srs.CockpitRadio{{Name: "C", MHz: gnd, On: true}}, now
	a.e.Tr.SetOwn(traffic.Obs{ID: "42", Type: "C-130J-30", Pilot: "Moi", Lat: lat, Lon: lon, AltM: 10, AGLm: 1}, now)
	s.begin(false)
	s.groupTick(now)
	friend := func(name, id string) *srs.GroupPeer {
		p := &srs.GroupPeer{At: now, St: srs.GroupState{Pilot: name, ID: id, Type: "C-130J-30", F: []float64{gnd}}}
		s.grp.Got["g-"+name] = p
		return p
	}
	al, bob, dan := friend("Al", "50"), friend("Bob", "50"), friend("Dan", "42")
	hear := func(p *srs.GroupPeer, text string) srs.GroupMsg {
		s.grp.Out = nil
		s.groupHear("g-"+p.Name(), p, srs.GroupMsg{T: srs.SaidPilot, To: s.net.LinkGuid(), Text: text, F: []float64{gnd}, On: true})
		for _, m := range s.grp.Out {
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
	if len(s.seats) != 2 {
		t.Error("seats", len(s.seats))
	}
}

func TestCrewAboard(t *testing.T) {
	a := newApp(t.TempDir())
	now := time.Now()
	lat, lon := geo.Batumi.Geo(geo.Batumi.Parking)
	o := traffic.Obs{ID: "1", Type: "F-14B", Pilot: "Moi", Lat: lat, Lon: lon, AltM: 10, AGLm: 1}
	a.e.Tr.SetOwn(o, now)
	o.ID, o.Pilot = "2", "Bob"
	a.e.Tr.Put(o, now)
	if len(a.e.Tr.List()) != 1 {
		t.Error("two aircraft expected")
	}
	a.onCrew([]string{"Bob", ""})
	if len(a.e.Tr.List()) != 0 {
		t.Error("my aircraft is seen as another one")
	}
	if a.onCrew(nil); len(a.e.Tr.List()) != 1 {
		t.Error("Bob got out")
	}
}
