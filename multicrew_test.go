package main

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestCrewShared(t *testing.T) {
	srv := newFakeSRS(t)
	peer := func(name string, unit uint32, seat int, f float64) *srsPeer {
		p := &srsPeer{ClientGuid: "g-" + name, Name: name, Seat: seat, Coalition: 2, RadioInfo: &srsInfo{UnitID: unit, Unit: "C-130J-30", Radios: []srsRadio{{Freq: f * 1e6}}}}
		srv.cl[p.ClientGuid] = p
		return p
	}
	gnd := batumi.Freqs(svcGround)[0]
	al, bob, cid := peer("Viper 1-1 | Al", 50, 0, gnd), peer("Bob", 50, 1, gnd), peer("Cid", 51, 0, gnd)
	me, dan := peer("Complex", 42, 1, gnd), peer("Dan", 42, 0, gnd)
	a := newApp(t.TempDir())
	a.rec = &Recognizer{}
	a.cfg.Shared, a.cfg.SrsAddr, a.cfg.Source, a.cfg.RealFreq, a.cfg.Field = true, srv.l.Addr().String(), "dcs", true, "Batumi"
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
			lat, lon := batumi.Geo(batumi.Parking.Add(Vec{float64(i) * 80, 0}))
			o := Obs{ID: id, Type: "C-130J-30", Lat: lat, Lon: lon, AltM: 10, AGLm: 1, Pilot: []string{"Complex", "Viper 1-1 | Al", "Cid"}[i]}
			if i == 0 {
				a.e.Tr.SetOwn(o, now)
			} else {
				a.e.Tr.Put(o, now)
			}
			o.ID = "x" + id
			s.put(o, now, false)
		}
		if i := len(s.seats); i > 0 {
			o := Obs{ID: "tac", Type: "C-130J-30", Pilot: "Dan", AltM: 10, AGLm: 1} // le même avion vu par Tacview
			o.Lat, o.Lon = batumi.Geo(batumi.Parking.Add(Vec{30, 0}))
			a.e.Tr.Put(o, now)
		}
	}
	a.mu.Lock()
	s.vote.role = roleATC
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
	say := func(p *srsPeer, text string) string {
		s.message(*p, text, "essai", []float64{gnd}, tuning{Hz: gnd * 1e6}, "", nil)
		a.mu.Lock()
		defer a.mu.Unlock()
		return last("atc")
	}
	// Le copilote parle d'abord : l'indicatif vient du pilote.
	if r := say(bob, "Batumi Ground, Viper 1-1, request taxi"); !strings.Contains(strings.ToLower(r), "viper 1-1") || !strings.Contains(r, "taxi") {
		t.Error(r)
	}
	a.mu.Lock()
	x := s.seats[s.key(*al)]
	if x == nil || len(s.seats) != 1 || x != s.seat(*al) || x.eng.Tr.Own == nil {
		t.Fatalf("places %d", len(s.seats))
	}
	if x.eng.Pilots["own"].Pending == "" && x.eng.Pilots["own"].want == nil {
		t.Log("rien à collationner")
	}
	n := len(x.eng.Tr.List())
	if n != 2 {
		t.Error("trafic vu par l'équipage :", n)
	}
	a.mu.Unlock()
	// Le pilote collationne ; l'autre avion garde sa propre place.
	say(al, "Taxi to runway 13, Viper 1-1")
	say(cid, "Batumi Ground, Cid, radio check")
	a.mu.Lock()
	if len(s.seats) != 2 || s.seat(*cid) == x {
		t.Error("places", len(s.seats))
	}
	for _, l := range a.log {
		if strings.Contains(l.Text, "read back") {
			t.Error("collationnement refusé :", l.Text)
		}
	}
	a.mu.Unlock()
	// Dan est dans l'avion de l'hôte, sous un autre nom.
	if r := say(dan, "Batumi Ground, Colt 1-1, radio check"); !strings.Contains(r, "Colt 1-1") {
		t.Error(r)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	h := s.hostSeat()
	if len(s.seats) != 3 || !h.host || s.seat(*dan) != h || s.seat(*me) != h || !strings.Contains(last("joueur"), "Dan") || last("moi") != "" {
		t.Error("hôte :", len(s.seats), last("joueur"), last("moi"))
	}
	world()
	s.crewTick(s.peers(), time.Now())
	if l := a.e.Tr.List(); len(l) != 2 {
		t.Error("l'avion de l'hôte est vu comme un autre :", len(l))
	}
	if !strings.Contains(x.eng.Pilots["own"].accepted(), "|bob") && !strings.Contains(strings.ToLower(x.eng.Pilots["own"].accepted()), "bob") {
		t.Error("noms acceptés :", x.eng.Pilots["own"].accepted())
	}
	// Le pilote change d'avion : Bob garde la conversation, Al en ouvre une autre.
	peers := []srsPeer{*bob, *cid, *me, *dan}
	moved := *al
	moved.RadioInfo = &srsInfo{UnitID: 60, Radios: al.RadioInfo.Radios}
	s.crewTick(append(peers, moved), time.Now())
	if s.seats[s.base(*bob)] != x || s.seats[s.key(moved)] != nil || x.unit != 50 || len(x.mates) != 0 {
		t.Errorf("passage au copilote : %v %d %d", s.seats[s.base(*bob)] == x, x.unit, len(x.mates))
	}
	// Il remonte à bord.
	s.crewTick(append(peers, *al), time.Now())
	if s.seats[s.key(*al)] != x || len(x.mates) != 1 {
		t.Error("retour à bord")
	}
	// Bob part seul dans un autre avion, puis quitte.
	away := *bob
	away.RadioInfo = &srsInfo{UnitID: 0}
	s.crewTick([]srsPeer{*al, *cid, away, *me, *dan}, time.Now())
	if s.seats[s.key(*al)] != x || len(x.mates) != 0 {
		t.Error("départ du copilote")
	}
}

func TestCrewGroup(t *testing.T) {
	a := newApp(t.TempDir())
	a.syn, a.rec, a.speech = &Synth{}, &Recognizer{}, make(chan speech, 50)
	srv := newFakeSRS(t)
	a.cfg.Shared, a.cfg.Group, a.cfg.SrsAddr, a.cfg.Source, a.cfg.RealFreq, a.cfg.Field = true, true, srv.l.Addr().String(), "dcs", true, "Batumi"
	a.cfg.GroupCode, a.player, a.ownID, a.e.Slips = "ABCDE-FGHIJ", "Moi", "42", false
	a.mu.Lock()
	defer a.mu.Unlock()
	a.setShared()
	s := a.sh
	defer func() { a.cfg.Shared = false; a.setShared() }()
	s.vote.role = roleATC
	gnd := batumi.Freqs(svcGround)[0]
	now := time.Now()
	lat, lon := batumi.Geo(batumi.Parking)
	a.radios, a.radiosAt = []cockpitRadio{{Name: "C", MHz: gnd, On: true}}, now
	a.e.Tr.SetOwn(Obs{ID: "42", Type: "C-130J-30", Pilot: "Moi", Lat: lat, Lon: lon, AltM: 10, AGLm: 1}, now)
	s.begin(false)
	s.groupTick(now)
	friend := func(name, id string) *groupPeer {
		p := &groupPeer{at: now, st: groupState{Pilot: name, ID: id, Type: "C-130J-30", F: []float64{gnd}}}
		s.grp.got["g-"+name] = p
		return p
	}
	al, bob, dan := friend("Al", "50"), friend("Bob", "50"), friend("Dan", "42")
	hear := func(p *groupPeer, text string) groupMsg {
		s.grp.out = nil
		s.groupHear("g-"+p.name(), p, groupMsg{T: saidPilot, To: s.net.linkGuid(), Text: text, F: []float64{gnd}, On: true})
		for _, m := range s.grp.out {
			if m.T == saidATC {
				return m
			}
		}
		return groupMsg{}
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
		t.Error("places", len(s.seats))
	}
}

func TestCrewAboard(t *testing.T) {
	a := newApp(t.TempDir())
	now := time.Now()
	lat, lon := batumi.Geo(batumi.Parking)
	o := Obs{ID: "1", Type: "F-14B", Pilot: "Moi", Lat: lat, Lon: lon, AltM: 10, AGLm: 1}
	a.e.Tr.SetOwn(o, now)
	o.ID, o.Pilot = "2", "Bob"
	a.e.Tr.Put(o, now)
	if len(a.e.Tr.List()) != 1 {
		t.Error("deux avions attendus")
	}
	a.onCrew([]string{"Bob", ""})
	if len(a.e.Tr.List()) != 0 {
		t.Error("mon avion est vu comme un autre")
	}
	if a.onCrew(nil); len(a.e.Tr.List()) != 1 {
		t.Error("Bob est descendu")
	}
}
