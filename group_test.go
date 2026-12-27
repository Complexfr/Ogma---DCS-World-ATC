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
		t.Error("même code refusé")
	}
	if _, ok := b.open("autre", u); ok {
		t.Error("annonce recopiée par une autre connexion acceptée")
	}
	if _, ok := c.open("moi", u); ok || strings.Contains(u, "Bob") {
		t.Error("lisible sans le code")
	}
	for _, x := range []string{"", groupTag + "|1|", groupTag + "|1|%%", groupTag + "|2|" + u, u[:len(u)-5]} {
		if _, ok := a.open("moi", x); ok {
			t.Error("accepté :", x)
		}
	}
}

// Trois amis et un inconnu sur le serveur SRS d'un autre.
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
	// L'inconnu voit tout ce que le serveur SRS relaie.
	spy := newSRSNet(addr, func(talk) { t.Error("une voix est passée par SRS") })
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
			a.cfg.GroupCode = "ZZZZZ-ZZZZZ" // un autre groupe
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
				t.Error("deux contrôles")
			}
			lead = i
		}
		a.mu.Unlock()
	}
	if lead < 0 {
		t.Fatal("aucun contrôle")
	}
	boss, me, pal := l[lead], l[(lead+1)%3], l[(lead+2)%3]
	boss.mu.Lock()
	if n := len(boss.e.Tr.Others); n != 2 {
		t.Errorf("avions connus : %d", n)
	}
	t.Log(boss.sh.linkView(), boss.sh.view())
	boss.mu.Unlock()
	if l[3].mu.Lock(); !l[3].sh.active() || len(l[3].e.Tr.Others) != 0 || !strings.Contains(l[3].sh.linkView()["text"].(string), "même code") {
		t.Error("groupes mélangés :", l[3].sh.linkView())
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
	pal.mu.Lock() // l'ami est sur la tour, il n'entend pas le sol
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
		t.Fatalf("pas de réponse : %+v", me.log)
	}
	t.Log("réponse en", time.Since(start).Round(time.Millisecond), ":", got[0].who, ":", got[0].text)
	if !strings.Contains(got[0].text, me.cfg.Callsign) || !strings.Contains(strings.ToLower(got[0].text), "taxi") || !got[0].mine {
		t.Errorf("%+v", got[0])
	}
	time.Sleep(500 * time.Millisecond)
	if s := drain(boss); len(s) != 1 || s[0].mine { // même fréquence : il l'entend une fois
		t.Errorf("le contrôle entend %d messages", len(s))
	}
	if s := drain(pal); len(s) != 0 {
		t.Errorf("l'ami sur une autre fréquence entend %+v", s)
	}
	// Celui dont l'Ogma contrôle parle aussi, et les autres l'entendent.
	boss.hear("Batumi Ground, "+boss.cfg.Callsign+", request taxi", "essai")
	time.Sleep(time.Second)
	if a, b := drain(boss), drain(me); len(a) != 1 || len(b) != 1 || a[0].text != b[0].text || b[0].mine {
		t.Errorf("réponse au contrôle : %+v / %+v", a, b)
	}
	// Une fréquence sans personne : la raison revient au pilote.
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
		t.Error("raison non rendue")
	}
	me.mu.Unlock()
	// Relais, puis la conversation continue.
	boss.mu.Lock()
	boss.cfg.Shared = false
	boss.setShared()
	boss.mu.Unlock()
	time.Sleep(9 * time.Second)
	drain(me)
	me.mu.Lock()
	pal.mu.Lock()
	if me.sh.active() == pal.sh.active() {
		t.Error("relais : pas un seul contrôle")
	}
	pal.mu.Unlock()
	me.mu.Unlock()
	me.hear("Batumi Ground, "+me.cfg.Callsign+", request taxi", "essai")
	time.Sleep(time.Second)
	if s := drain(me); len(s) != 1 {
		t.Errorf("après le relais : %+v", s)
	}
	// Ce que voit le serveur SRS : des connexions sans radio, rien de lisible.
	spy.mu.Lock()
	defer spy.mu.Unlock()
	seen := 0
	for _, p := range spy.peers {
		if !strings.HasPrefix(p.RadioInfo.Unit, groupTag) {
			continue
		}
		seen++
		if s := fmt.Sprintf("%+v %+v", *p, *p.RadioInfo); strings.Contains(s, "Joueur") || strings.Contains(s, "Viper") || p.Pos["lat"] != 0 || p.Name != groupName {
			t.Error("le serveur en voit trop :", s)
		}
		for _, r := range p.RadioInfo.Radios {
			if r.Mod != modOff {
				t.Error("une radio est annoncée")
			}
		}
	}
	if seen != 3 {
		t.Errorf("%d connexions vues", seen)
	}
}

// En Partagé, l'Ogma de l'hôte de la partie passe devant, sauf si une personne contrôle.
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
		t.Error("hôte :", x)
	}
	vs["a"].want = true
	if x := run(15, vs); x != "a" {
		t.Error("personne :", x)
	}
	if x := run(30, vs); x != "a" {
		t.Error("la personne perd la main :", x)
	}
	vs["a"].want = false
	if x := run(15, vs); x != "b" {
		t.Error("retour à l'hôte :", x)
	}
}

// Avions IA : commandés en Solo et en Partagé, jamais entre amis.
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
		t.Error("partagé, hôte de la partie")
	}
	a.sh.vote.role = roleReady
	if a.sh.iaSeat(x, x.eng); on() || x.eng.Order != nil {
		t.Error("un autre Ogma contrôle")
	}
	a.sh.vote.role, a.sh.grp = roleATC, &friends{}
	if a.sh.iaSeat(x, x.eng); on() || x.eng.Order != nil || a.iaMay() {
		t.Error("entre amis")
	}
	*sent = nil
	a.escortHear("escort, attack")
	a.ia.state, a.sh.grp = "client", nil
	a.sh.iaSeat(x, x.eng)
	a.escortHear("escort, attack")
	if on() || x.eng.Order != nil || strings.Contains(strings.Join(*sent, ","), "order") {
		t.Error("serveur d'un autre :", *sent)
	}
}

// Celui qui contrôle est aussi connecté à SRS avec son propre client : il ne doit
// pas devenir son propre ami et entendre l'ATC deux fois.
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
		t.Errorf("messages %d, voix %d, places %d", n, len(a.speech), len(s.seats))
	}
	a.cfg.Shared = false
	a.setShared()
}
