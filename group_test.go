package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestGroupCode(t *testing.T) {
	for in, want := range map[string]string{"abcde fghij": "ABCDE-FGHIJ", "ABCDE-FGHIJ": "ABCDE-FGHIJ", " a|b\"c ": "ABC", "": ""} {
		if g := groupCode(in); g != want {
			t.Errorf("%q : %q", in, g)
		}
	}
	a, _ := newGroup("abcde-fghij")
	b, _ := newGroup("ABCDEFGHIJ")
	c, _ := newGroup("ABCDEFGHIK")
	u := a.lock("moi", groupState{Pilot: "Bob"})
	if st, ok := b.open("moi", u); !ok || st.Pilot != "Bob" {
		t.Error("same code refused")
	}
	if _, ok := b.open("autre", u); ok {
		t.Error("announcement copied by another connection accepted")
	}
	if _, ok := c.open("moi", u); ok || strings.Contains(u, "Bob") {
		t.Error("readable without the code")
	}
	for _, x := range []string{"", groupTag + "|1|", groupTag + "|1|%%", groupTag + "|2|" + u, u[:len(u)-5]} {
		if _, ok := a.open("moi", x); ok {
			t.Error("accepted:", x)
		}
	}
}

// Three friends and a stranger on someone else's SRS server.
func TestGroup(t *testing.T) {
	addr := ""
	if bin := os.Getenv("OGMA_SRS_SERVER"); bin != "" {
		srv := exec.Command(bin, "--port", "5994")
		srv.Dir = t.TempDir()
		if err := srv.Start(); err != nil {
			t.Fatal(err)
		}
		defer func() { srv.Process.Kill(); srv.Wait() }()
		addr = "127.0.0.1:5994"
		time.Sleep(12 * time.Second)
	} else {
		addr = newFakeSRS(t).l.Addr().String()
	}
	// The stranger sees everything the SRS server relays.
	spy := newSRSNet(addr, func(talk) { t.Error("a voice went through SRS") })
	spy.all = true
	defer spy.Close()
	stop := make(chan struct{})
	defer close(stop)
	var l []*App
	for i := range 4 {
		a := newApp(t.TempDir())
		a.syn, a.rec = &Synth{}, &Recognizer{}
		a.speech = make(chan speech, 200)
		a.cfg.Shared, a.cfg.Group, a.cfg.SrsAddr, a.cfg.Source, a.cfg.RealFreq = true, true, addr, "dcs", true
		a.cfg.GroupCode = "ABCDE-FGHIJ"
		a.cfg.Callsign = fmt.Sprintf("Viper %d-1", i+1)
		if i == 3 {
			a.cfg.GroupCode = "ZZZZZ-ZZZZZ" // another group
		}
		a.player, a.ownID = fmt.Sprint("Joueur ", i+1), fmt.Sprint(100+i)
		a.radios = []cockpitRadio{{Name: "COMM 1", MHz: batumi.Freqs(svcGround)[0], On: true}}
		l = append(l, a)
		a.mu.Lock()
		a.setShared()
		a.mu.Unlock()
		go func() {
			for {
				select {
				case <-stop:
					return
				case now := <-time.After(200 * time.Millisecond):
					a.mu.Lock()
					lat, lon := batumi.Geo(batumi.Parking.Add(Vec{float64(i) * 60, 0}))
					a.radiosAt = now
					a.e.Tr.SetOwn(Obs{ID: a.ownID, Type: "F-16C_50", Pilot: a.player, Lat: lat, Lon: lon, AltM: 10, AGLm: 1}, now)
					if a.sh != nil {
						a.sh.tick(now)
					}
					a.mu.Unlock()
				}
			}
		}()
	}
	defer func() {
		for _, a := range l {
			a.mu.Lock()
			a.cfg.Shared = false
			a.setShared()
			a.mu.Unlock()
		}
	}()
	time.Sleep(9 * time.Second)
	lead := -1
	for i, a := range l[:3] {
		a.mu.Lock()
		if a.sh.active() {
			if lead >= 0 {
				t.Error("two in control")
			}
			lead = i
		}
		a.mu.Unlock()
	}
	if lead < 0 {
		t.Fatal("none in control")
	}
	boss, me, pal := l[lead], l[(lead+1)%3], l[(lead+2)%3]
	boss.mu.Lock()
	if n := len(boss.e.Tr.Others); n != 2 {
		t.Errorf("known aircraft: %d", n)
	}
	t.Log(boss.sh.linkView(), boss.sh.view())
	boss.mu.Unlock()
	if l[3].mu.Lock(); !l[3].sh.active() || len(l[3].e.Tr.Others) != 0 || !strings.Contains(l[3].sh.linkView()["text"].(string), "même code") {
		t.Error("groups mixed up:", l[3].sh.linkView())
	}
	l[3].mu.Unlock()

	drain := func(a *App) (s []speech) {
		for {
			select {
			case x := <-a.speech:
				s = append(s, x)
			default:
				return
			}
		}
	}
	for _, a := range l {
		drain(a)
	}
	pal.mu.Lock() // the friend is on tower, they do not hear ground
	pal.radios[0].MHz = batumi.Freqs(svcTower)[0]
	pal.mu.Unlock()
	time.Sleep(3 * time.Second)
	start := time.Now()
	me.hear("Batumi Ground, "+me.cfg.Callsign+", request taxi", "essai")
	var got []speech
	for len(got) == 0 && time.Since(start) < 5*time.Second {
		time.Sleep(20 * time.Millisecond)
		got = drain(me)
	}
	if len(got) == 0 {
		me.mu.Lock()
		t.Fatalf("no answer: %+v", me.log)
	}
	t.Log("answer in", time.Since(start).Round(time.Millisecond), ":", got[0].who, ":", got[0].text)
	if !strings.Contains(got[0].text, me.cfg.Callsign) || !strings.Contains(strings.ToLower(got[0].text), "taxi") || !got[0].mine {
		t.Errorf("%+v", got[0])
	}
	time.Sleep(500 * time.Millisecond)
	if s := drain(boss); len(s) != 1 || s[0].mine { // same frequency: they hear it once
		t.Errorf("the one in control hears %d messages", len(s))
	}
	if s := drain(pal); len(s) != 0 {
		t.Errorf("the friend on another frequency hears %+v", s)
	}
	// The one whose Ogma is in control talks too, and the others hear them.
	boss.hear("Batumi Ground, "+boss.cfg.Callsign+", request taxi", "essai")
	time.Sleep(time.Second)
	if a, b := drain(boss), drain(me); len(a) != 1 || len(b) != 1 || a[0].text != b[0].text || b[0].mine {
		t.Errorf("answer to the one in control: %+v / %+v", a, b)
	}
	// A frequency with nobody on it: the reason gets back to the pilot.
	me.hearOn("hello", "essai", []float64{99.5}, true)
	time.Sleep(time.Second)
	me.mu.Lock()
	lost := ""
	for _, x := range me.log {
		if x.Text == "hello" {
			lost = x.Lost
		}
	}
	if lost == "" {
		t.Error("reason not returned")
	}
	me.mu.Unlock()
	// Takeover, then the conversation goes on.
	boss.mu.Lock()
	boss.cfg.Shared = false
	boss.setShared()
	boss.mu.Unlock()
	time.Sleep(9 * time.Second)
	drain(me)
	me.mu.Lock()
	pal.mu.Lock()
	if me.sh.active() == pal.sh.active() {
		t.Error("takeover: not exactly one in control")
	}
	pal.mu.Unlock()
	me.mu.Unlock()
	me.hear("Batumi Ground, "+me.cfg.Callsign+", request taxi", "essai")
	time.Sleep(time.Second)
	if s := drain(me); len(s) != 1 {
		t.Errorf("after the takeover: %+v", s)
	}
	// What the SRS server sees: connections without a radio, nothing readable.
	spy.mu.Lock()
	defer spy.mu.Unlock()
	seen := 0
	for _, p := range spy.peers {
		if !strings.HasPrefix(p.RadioInfo.Unit, groupTag) {
			continue
		}
		seen++
		if s := fmt.Sprintf("%+v %+v", *p, *p.RadioInfo); strings.Contains(s, "Joueur") || strings.Contains(s, "Viper") || p.Pos["lat"] != 0 || p.Name != groupName {
			t.Error("the server sees too much:", s)
		}
		for _, r := range p.RadioInfo.Radios {
			if r.Mod != modOff {
				t.Error("a radio is announced")
			}
		}
	}
	if seen != 3 {
		t.Errorf("%d connections seen", seen)
	}
}

// In Shared mode, the Ogma of the game host goes first, unless a person is controlling.
func TestHostLeads(t *testing.T) {
	now := time.Unix(1e9, 0)
	run := func(n int, vs map[string]*election) (lead string) {
		for range n {
			now = now.Add(time.Second)
			role := map[string]string{}
			for id, v := range vs {
				role[id] = v.role
			}
			for id, v := range vs {
				var l []mate
				for o, r := range role {
					if o != id && r != "" {
						l = append(l, mate{guid: o, role: r})
					}
				}
				v.step(id, true, true, l, false, now)
			}
		}
		for id, v := range vs {
			if v.role == roleATC {
				lead += id
			}
		}
		return
	}
	vs := map[string]*election{"a": {}, "b": {}}
	if x := run(15, vs); x != "a" {
		t.Fatal(x)
	}
	vs["b"].host = true
	if x := run(15, vs); x != "b" {
		t.Error("host:", x)
	}
	vs["a"].want = true
	if x := run(15, vs); x != "a" {
		t.Error("person:", x)
	}
	if x := run(30, vs); x != "a" {
		t.Error("the person loses control:", x)
	}
	vs["a"].want = false
	if x := run(15, vs); x != "b" {
		t.Error("back to the host:", x)
	}
}

// AI aircraft: commanded in Solo and Shared, never in Friends only.
func TestAIModes(t *testing.T) {
	c, sent := iaRig(t)
	a := c.a
	a.mu.Lock()
	defer a.mu.Unlock()
	on := func() bool { a.iaTick(time.Now()); return a.e.Order != nil }
	if !on() {
		t.Error("solo")
	}
	a.sh = &Shared{a: a, net: &srsNet{}, vote: election{role: roleATC}}
	x := &seat{peer: srsPeer{Name: "Ami"}, eng: newEngine(a.e.F)}
	if a.sh.iaSeat(x, x.eng); !on() || x.eng.Order == nil {
		t.Error("shared, game host")
	}
	a.sh.vote.role = roleReady
	if a.sh.iaSeat(x, x.eng); on() || x.eng.Order != nil {
		t.Error("another Ogma controls")
	}
	a.sh.vote.role, a.sh.grp = roleATC, &friends{}
	if a.sh.iaSeat(x, x.eng); on() || x.eng.Order != nil || a.iaMay() {
		t.Error("friends only")
	}
	*sent = nil
	a.escortHear("escort, attack")
	a.ia.state, a.sh.grp = "client", nil
	a.sh.iaSeat(x, x.eng)
	a.escortHear("escort, attack")
	if on() || x.eng.Order != nil || strings.Contains(strings.Join(*sent, ","), "order") {
		t.Error("someone else's server:", *sent)
	}
}

// The one in control is also connected to SRS with their own client: they must not
// become their own friend and hear ATC twice.
func TestGroupOnce(t *testing.T) {
	srv := newFakeSRS(t)
	srv.cl["client-srs"] = &srsPeer{ClientGuid: "client-srs", Name: "Complex", RadioInfo: &srsInfo{UnitID: 42, Unit: "Su-25"}}
	a := newApp(t.TempDir())
	a.syn, a.rec, a.speech = &Synth{}, &Recognizer{}, make(chan speech, 50)
	a.cfg.Shared, a.cfg.Group, a.cfg.SrsAddr, a.cfg.Source, a.cfg.RealFreq = true, true, srv.l.Addr().String(), "dcs", true
	a.cfg.GroupCode, a.player, a.ownID, a.e.Slips = "ABCDE-FGHIJ", "Complex", "42", false
	a.mu.Lock()
	a.setShared()
	s := a.sh
	a.mu.Unlock()
	for range 50 {
		if time.Sleep(100 * time.Millisecond); len(s.net.Peers()) > 0 {
			break
		}
	}
	a.mu.Lock()
	s.vote.role = roleATC
	now := time.Now()
	lat, lon := batumi.Geo(batumi.Parking)
	a.radios, a.radiosAt = []cockpitRadio{{Name: "C", MHz: batumi.Freqs(svcGround)[0], On: true}}, now
	a.e.Tr.SetOwn(Obs{ID: "42", Type: "Su-25", Pilot: "Complex", Lat: lat, Lon: lon, AltM: 10, AGLm: 1}, now)
	s.begin(false)
	s.groupTick(now)
	a.mu.Unlock()
	a.hear("Batumi Ground, Colt 1-1, radio check", "essai")
	a.mu.Lock()
	defer a.mu.Unlock()
	n := 0
	for _, l := range a.log {
		if l.Who == "atc" {
			n++
		}
	}
	if n != 1 || len(a.speech) != 1 || len(s.seats) != 1 || !s.hostSeat().host {
		t.Log(a.log)
		t.Errorf("messages %d, voices %d, seats %d", n, len(a.speech), len(s.seats))
	}
	a.cfg.Shared = false
	a.setShared()
}
