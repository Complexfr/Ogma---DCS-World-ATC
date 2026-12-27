package main

import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestVoicePacket(t *testing.T) {
	g := newGuid()
	if len(g) != 22 {
		t.Fatal(g)
	}
	v := voicePacket{audio: []byte{1, 2, 3}, on: []tuning{{131e6, 0}, {260.2e6, 0}}, unit: 7, num: 42, guid: g}
	x, ok := decodeVoice(encodeVoice(v))
	if !ok || x.guid != g || x.num != 42 || x.unit != 7 || len(x.on) != 2 || x.on[1].Hz != 260.2e6 || len(x.audio) != 3 || x.enc {
		t.Fatalf("%+v", x)
	}
	if _, ok := decodeVoice(make([]byte, 80)); ok {
		t.Fatal("paquet faux accepté")
	}
}

func TestResample(t *testing.T) {
	x := make([]float32, 22050)
	for i := range x {
		x[i] = float32(math.Sin(2 * math.Pi * 1000 * float64(i) / 22050))
	}
	y := resample(x, 22050, 16000)
	e := 0.0
	for i := 200; i < len(y)-200; i++ {
		e = math.Max(e, math.Abs(float64(y[i])-math.Sin(2*math.Pi*1000*float64(i)/16000)))
	}
	if len(y) != 16000 || e > 0.02 {
		t.Fatal(len(y), e)
	}
}

func TestLearnCall(t *testing.T) {
	for in, want := range map[string]string{
		"Batumi Tower, Viper two one, request taxi": "Viper 2-1", "Enfield 1 1 ready": "Enfield 1-1", "runway one three": "", "Uzi 3, airborne": "Uzi 3",
	} {
		if g := learnCall(in); g != want {
			t.Errorf("%q : %q", in, g)
		}
	}
}

// Deux joueurs au même terrain : l'ATC ne donne la piste qu'à l'un des deux.
func TestTwoPilots(t *testing.T) {
	now := time.Now()
	mk := func(name string) (*Engine, *Pilot, *string) {
		e := newEngine(batumi)
		e.Now = func() time.Time { return now }
		out := new(string)
		e.Out = func(_ *Pilot, s string) { *out = s }
		return e, e.Pilot("own", name), out
	}
	a, pa, oa := mk("Viper 1-1")
	b, pb, ob := mk("Colt 1-1")
	a.Peers = []*Engine{a, b}
	b.Peers = a.Peers
	put := func(own, other *Engine, id string, v Vec, alt, agl float64) {
		lat, lon := batumi.Geo(v)
		o := Obs{ID: id, Pilot: id, Type: "FA-18C_hornet", Lat: lat, Lon: lon, AltM: alt, AGLm: agl}
		own.Tr.SetOwn(o, now)
		other.Tr.Put(o, now)
	}
	rwy := batumi.DepCalm
	for range 4 {
		now = now.Add(time.Second)
		put(a, b, "xA", batumi.HoldPos(rwy), 10, 1)
		put(b, a, "xB", batumi.HoldPos(rwy).Add(Vec{0, 60}), 10, 1)
	}
	pa.Phase, pb.Phase = phHold, phHold
	a.Hear(pa, "Batumi Tower, Viper 1-1, ready for immediate departure")
	b.Hear(pb, "Batumi Tower, Colt 1-1, ready for departure")
	if !strings.Contains(*oa, "cleared for takeoff") || !strings.Contains(*ob, "hold short") {
		t.Fatalf("%q / %q", *oa, *ob)
	}
}

// Essai complet contre un vrai serveur SRS : OGMA_SRS_SERVER et OGMA_MODELS.
func TestSharedSRS(t *testing.T) {
	bin, d := os.Getenv("OGMA_SRS_SERVER"), os.Getenv("OGMA_MODELS")
	if bin == "" || d == "" {
		t.Skip("serveur SRS ou modèles absents")
	}
	srv := exec.Command(bin, "--port", "5992", "--coalitionSecurity", "true")
	srv.Dir = t.TempDir()
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Process.Kill()
	time.Sleep(4 * time.Second)
	if err := loadSherpa(d + "/lib"); err != nil {
		t.Fatal(err)
	}
	syn, err := newSynth(d+"/tts", 4)
	if err != nil {
		t.Fatal(err)
	}
	rec, err := newRecognizer(d+os.Getenv("OGMA_STT"), 4)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(t.TempDir())
	a.syn, a.rec = syn, rec
	a.cfg.Shared, a.cfg.SrsAddr, a.cfg.Source = true, "127.0.0.1:5992", "dcs"
	a.e.WindOK, a.e.WindDir, a.e.WindKt, a.e.QNH = true, 300, 6, 1013
	a.mu.Lock()
	a.setShared()
	a.mu.Unlock()
	go a.ticks()
	type player struct {
		n   *srsNet
		got chan string
	}
	join := func(name string, side int, unit uint32, v Vec, mhz ...float64) *player {
		p := &player{got: make(chan string, 10)}
		p.n = newSRSNet("127.0.0.1:5992", func(x talk) { p.got <- rec.Transcribe(x.pcm, srsRate) })
		c := p.n.conns[0]
		p.n.mu.Lock()
		c.name, c.side, c.unit = name, side, unit
		p.n.all = true
		p.n.mu.Unlock()
		var l []tuning
		for _, f := range mhz {
			l = append(l, tuning{f * 1e6, 0})
		}
		p.n.Listen(map[int][]tuning{side: l})
		go func() {
			for range time.Tick(time.Second) {
				lat, lon := batumi.Geo(v)
				a.mu.Lock()
				a.put(Obs{ID: "x" + itoa(unit), Pilot: "?" + name, Type: "F-16C_50", Lat: lat, Lon: lon, AltM: 10, AGLm: 1}, time.Now(), false)
				a.mu.Unlock()
			}
		}()
		return p
	}
	bob := join("Viper 2-1 | Bob", 2, 101, batumi.Parking, batumi.Freqs(svcGround)[0], 251)
	ann := join("Ann", 1, 102, batumi.Parking.Add(Vec{50, 0}), batumi.Freqs(svcGround)[0], batumi.AtisFreqs()[0])
	time.Sleep(4 * time.Second)
	say := func(p *player, side int, f float64, text string) {
		pcm, rate := syn.Say(text, 30, 1)
		p.n.Say(side, tuning{f * 1e6, 0}, func() []float32 { return resample(pcm, rate, srsRate) }, func() {})
	}
	wait := func(p *player, want string) {
		t.Helper()
		end := time.After(25 * time.Second)
		for {
			select {
			case s := <-p.got:
				t.Logf("entendu : %s", s)
				if strings.Contains(strings.ToLower(s), want) {
					return
				}
			case <-end:
				a.mu.Lock()
				defer a.mu.Unlock()
				t.Errorf("%q jamais entendu ; %+v ; %+v", want, a.log, a.sh.view())
				return
			}
		}
	}
	wait(ann, "information")
	say(bob, 2, batumi.Freqs(svcGround)[0], "Batumi Ground, Viper two one, request start up.")
	wait(bob, "viper")
	say(ann, 1, batumi.Freqs(svcGround)[0], "Batumi Ground, Ann, request taxi.")
	wait(ann, "holding point")
	// Une personne tient le sol : Ogma se tait et propose, puis dit sur demande.
	a.mu.Lock()
	a.controlCmd(`{"do":"hold","svc":"ground","on":true}`)
	n := len(a.log)
	a.mu.Unlock()
	say(bob, 2, batumi.Freqs(svcGround)[0], "Batumi Ground, Viper two one, request taxi.")
	time.Sleep(9 * time.Second)
	a.mu.Lock()
	for _, x := range a.log[n:] {
		if x.Who == "atc" {
			t.Errorf("Ogma parle sur une position tenue : %s", x.Text)
		}
	}
	if len(a.control.asks) == 0 {
		t.Error("aucune proposition")
	} else {
		k := a.control.asks[0]
		t.Logf("proposition : %s, %s", k.key, k.text)
		if err := a.controlCmd(fmt.Sprintf(`{"do":"say","id":%d,"text":"Viper 2-1, hold position, a truck is crossing."}`, k.id)); err != nil {
			t.Error(err)
		}
	}
	a.mu.Unlock()
	wait(bob, "truck")
	a.mu.Lock()
	a.controlCmd(`{"do":"hold","svc":"ground","on":false}`)
	a.mu.Unlock()
	say(bob, 2, 251, "Fox two, fox two, splash one bandit.") // hors ATC : ignoré
	time.Sleep(3 * time.Second)
	a.mu.Lock()
	for _, x := range a.log {
		t.Logf("%s %s [%s] %s", x.Who, x.Text, x.Note, x.Lost)
		if strings.Contains(strings.ToLower(x.Text), "splash") {
			t.Error("message privé transcrit")
		}
	}
	t.Logf("%+v", a.sh.view())
	a.mu.Unlock()
}
