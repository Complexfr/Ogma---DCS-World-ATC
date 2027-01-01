package app

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"ogma/internal/adapter/srs"
	"ogma/internal/adapter/voice"
	"ogma/internal/app/core"
	"ogma/internal/app/multi"
	"ogma/internal/domain/atc"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
	"ogma/internal/testkit"
)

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
		addr = testkit.NewFakeSRS(t).Addr
	}
	// The stranger sees everything the SRS server relays.
	spy := srs.NewNet(addr, func(srs.Talk) { t.Error("a voice went through SRS") })
	spy.All = true
	defer spy.Close()
	stop := make(chan struct{})
	defer close(stop)
	var l []*App
	for i := range 4 {
		a := newApp(t.TempDir())
		a.Syn, a.Rec = &voice.Synth{}, &voice.Recognizer{}
		a.Speech = make(chan core.Speech, 200)
		a.Cfg.Shared, a.Cfg.Group, a.Cfg.SrsAddr, a.Cfg.Source, a.Cfg.RealFreq = true, true, addr, "dcs", true
		a.Cfg.GroupCode = "ABCDE-FGHIJ"
		a.Cfg.Callsign = fmt.Sprintf("Viper %d-1", i+1)
		if i == 3 {
			a.Cfg.GroupCode = "ZZZZZ-ZZZZZ" // another group
		}
		a.Player, a.OwnID = fmt.Sprint("Joueur ", i+1), fmt.Sprint(100+i)
		a.Sets = []srs.CockpitRadio{{Name: "COMM 1", MHz: geo.Batumi.Freqs(station.Ground)[0], On: true}}
		l = append(l, a)
		a.Mu.Lock()
		a.Sharing.SetShared()
		a.Mu.Unlock()
		go func() {
			for {
				select {
				case <-stop:
					return
				case now := <-time.After(200 * time.Millisecond):
					a.Mu.Lock()
					lat, lon := geo.Batumi.Geo(geo.Batumi.Parking.Add(geo.Vec{X: float64(i) * 60, Y: 0}))
					a.RadiosAt = now
					a.E.Tr.SetOwn(traffic.Obs{ID: a.OwnID, Type: "F-16C_50", Heli: true, Pilot: a.Player, Lat: lat, Lon: lon, AltM: 10, AGLm: 1}, now)
					if a.Sharing.Sh != nil {
						a.Sharing.Sh.Tick(now)
					}
					a.Mu.Unlock()
				}
			}
		}()
	}
	defer func() {
		for _, a := range l {
			a.Mu.Lock()
			a.Cfg.Shared = false
			a.Sharing.SetShared()
			a.Mu.Unlock()
		}
	}()
	time.Sleep(9 * time.Second)
	lead := -1
	for i, a := range l[:3] {
		a.Mu.Lock()
		if a.Sharing.Sh.Active() {
			if lead >= 0 {
				t.Error("two in control")
			}
			lead = i
		}
		a.Mu.Unlock()
	}
	if lead < 0 {
		t.Fatal("none in control")
	}
	boss, me, pal := l[lead], l[(lead+1)%3], l[(lead+2)%3]
	boss.Mu.Lock()
	if n := len(boss.E.Tr.Others); n != 2 {
		t.Errorf("known aircraft: %d", n)
	}
	for _, x := range boss.E.Tr.Others {
		if !x.Heli {
			t.Error("the group does not know that", x.Pilot, "flies a helicopter")
		}
	}
	t.Log(boss.Sharing.Sh.LinkView(), boss.Sharing.Sh.View())
	boss.Mu.Unlock()
	if l[3].Mu.Lock(); !l[3].Sharing.Sh.Active() || len(l[3].E.Tr.Others) != 0 || !strings.Contains(l[3].Sharing.Sh.LinkView()["text"].(string), "même code") {
		t.Error("groups mixed up:", l[3].Sharing.Sh.LinkView())
	}
	l[3].Mu.Unlock()

	drain := func(a *App) (s []core.Speech) {
		for {
			select {
			case x := <-a.Speech:
				s = append(s, x)
			default:
				return
			}
		}
	}
	for _, a := range l {
		drain(a)
	}
	pal.Mu.Lock() // the friend is on tower, they do not hear ground
	pal.Sets[0].MHz = geo.Batumi.Freqs(station.Tower)[0]
	pal.Mu.Unlock()
	time.Sleep(3 * time.Second)
	start := time.Now()
	me.Voices.Hear("Batumi Ground, "+me.Cfg.Callsign+", request taxi", "essai")
	var got []core.Speech
	for len(got) == 0 && time.Since(start) < 5*time.Second {
		time.Sleep(20 * time.Millisecond)
		got = drain(me)
	}
	if len(got) == 0 {
		me.Mu.Lock()
		t.Fatalf("no answer: %+v", me.Log)
	}
	t.Log("answer in", time.Since(start).Round(time.Millisecond), ":", got[0].Who, ":", got[0].Text)
	if !strings.Contains(got[0].Text, me.Cfg.Callsign) || !strings.Contains(strings.ToLower(got[0].Text), "taxi") || !got[0].Mine {
		t.Errorf("%+v", got[0])
	}
	time.Sleep(500 * time.Millisecond)
	if s := drain(boss); len(s) != 1 || s[0].Mine { // same frequency: they hear it once
		t.Errorf("the one in control hears %d messages", len(s))
	}
	if s := drain(pal); len(s) != 0 {
		t.Errorf("the friend on another frequency hears %+v", s)
	}
	// The one whose Ogma is in control talks too, and the others hear them.
	boss.Voices.Hear("Batumi Ground, "+boss.Cfg.Callsign+", request taxi", "essai")
	time.Sleep(time.Second)
	if a, b := drain(boss), drain(me); len(a) != 1 || len(b) != 1 || a[0].Text != b[0].Text || b[0].Mine {
		t.Errorf("answer to the one in control: %+v / %+v", a, b)
	}
	// A frequency with nobody on it: the reason gets back to the pilot.
	me.Voices.HearOn("hello", "essai", []float64{99.5}, true)
	time.Sleep(time.Second)
	me.Mu.Lock()
	lost := ""
	for _, x := range me.Log {
		if x.Text == "hello" {
			lost = x.Lost
		}
	}
	if lost == "" {
		t.Error("reason not returned")
	}
	me.Mu.Unlock()
	// Takeover, then the conversation goes on.
	boss.Mu.Lock()
	boss.Cfg.Shared = false
	boss.Sharing.SetShared()
	boss.Mu.Unlock()
	time.Sleep(9 * time.Second)
	drain(me)
	me.Mu.Lock()
	pal.Mu.Lock()
	if me.Sharing.Sh.Active() == pal.Sharing.Sh.Active() {
		t.Error("takeover: not exactly one in control")
	}
	pal.Mu.Unlock()
	me.Mu.Unlock()
	me.Voices.Hear("Batumi Ground, "+me.Cfg.Callsign+", request taxi", "essai")
	time.Sleep(time.Second)
	if s := drain(me); len(s) != 1 {
		t.Errorf("after the takeover: %+v", s)
	}
	// What the SRS server sees: connections without a radio, nothing readable.
	spy.Mu.Lock()
	defer spy.Mu.Unlock()
	seen := 0
	for _, p := range spy.Clients {
		if !strings.HasPrefix(p.RadioInfo.Unit, srs.GroupTag) {
			continue
		}
		seen++
		if s := fmt.Sprintf("%+v %+v", *p, *p.RadioInfo); strings.Contains(s, "Joueur") || strings.Contains(s, "Viper") || p.Pos["lat"] != 0 || p.Name != srs.GroupName {
			t.Error("the server sees too much:", s)
		}
		for _, r := range p.RadioInfo.Radios {
			if r.Mod != srs.ModOff {
				t.Error("a radio is announced")
			}
		}
	}
	if seen != 3 {
		t.Errorf("%d connections seen", seen)
	}
}

// AI aircraft: commanded in Solo and Shared, never in Friends only.
func TestAIModes(t *testing.T) {
	c, sent := iaRig(t)
	a := c.a
	a.Mu.Lock()
	defer a.Mu.Unlock()
	on := func() bool { a.Wingmates.IaTick(time.Now()); return a.E.Order != nil }
	if !on() {
		t.Error("solo")
	}
	a.Sharing.Sh = &multi.Shared{A: a.Sharing, Net: &srs.Net{}, Vote: srs.Election{Role: srs.RoleATC}}
	x := &multi.Seat{Peer: srs.Peer{Name: "Ami"}, Eng: atc.New(a.E.F)}
	if a.Sharing.Sh.IaSeat(x, x.Eng); !on() || x.Eng.Order == nil {
		t.Error("shared, game host")
	}
	a.Sharing.Sh.Vote.Role = srs.RoleReady
	if a.Sharing.Sh.IaSeat(x, x.Eng); on() || x.Eng.Order != nil {
		t.Error("another Ogma controls")
	}
	a.Sharing.Sh.Vote.Role, a.Sharing.Sh.Grp = srs.RoleATC, &srs.Friends{}
	if a.Sharing.Sh.IaSeat(x, x.Eng); on() || x.Eng.Order != nil || a.Wingmates.IaMay() {
		t.Error("friends only")
	}
	*sent = nil
	a.Wingmates.EscortHear("escort, attack")
	a.Wingmates.Ia.State, a.Sharing.Sh.Grp = "client", nil
	a.Sharing.Sh.IaSeat(x, x.Eng)
	a.Wingmates.EscortHear("escort, attack")
	if on() || x.Eng.Order != nil || strings.Contains(strings.Join(*sent, ","), "order") {
		t.Error("someone else's server:", *sent)
	}
}

// The one in control is also connected to SRS with their own client: they must not
// become their own friend and hear ATC twice.
func TestGroupOnce(t *testing.T) {
	srv := testkit.NewFakeSRS(t)
	srv.Join(&srs.Peer{ClientGuid: "client-srs", Name: "Complex", RadioInfo: &srs.Info{UnitID: 42, Unit: "Su-25"}})
	a := newApp(t.TempDir())
	a.Syn, a.Rec, a.Speech = &voice.Synth{}, &voice.Recognizer{}, make(chan core.Speech, 50)
	a.Cfg.Shared, a.Cfg.Group, a.Cfg.SrsAddr, a.Cfg.Source, a.Cfg.RealFreq = true, true, srv.Addr, "dcs", true
	a.Cfg.GroupCode, a.Player, a.OwnID, a.E.Slips = "ABCDE-FGHIJ", "Complex", "42", false
	a.Mu.Lock()
	a.Sharing.SetShared()
	s := a.Sharing.Sh
	a.Mu.Unlock()
	for range 50 {
		if time.Sleep(100 * time.Millisecond); len(s.Net.Peers()) > 0 {
			break
		}
	}
	a.Mu.Lock()
	s.Vote.Role = srs.RoleATC
	now := time.Now()
	lat, lon := geo.Batumi.Geo(geo.Batumi.Parking)
	a.Sets, a.RadiosAt = []srs.CockpitRadio{{Name: "C", MHz: geo.Batumi.Freqs(station.Ground)[0], On: true}}, now
	a.E.Tr.SetOwn(traffic.Obs{ID: "42", Type: "Su-25", Pilot: "Complex", Lat: lat, Lon: lon, AltM: 10, AGLm: 1}, now)
	s.Begin(false)
	s.GroupTick(now)
	a.Mu.Unlock()
	a.Voices.Hear("Batumi Ground, Colt 1-1, radio check", "essai")
	a.Mu.Lock()
	defer a.Mu.Unlock()
	n := 0
	for _, l := range a.Log {
		if l.Who == "atc" {
			n++
		}
	}
	if n != 1 || len(a.Speech) != 1 || len(s.Seats) != 1 || !s.HostSeat().Host {
		t.Log(a.Log)
		t.Errorf("messages %d, voices %d, seats %d", n, len(a.Speech), len(s.Seats))
	}
	a.Cfg.Shared = false
	a.Sharing.SetShared()
}
