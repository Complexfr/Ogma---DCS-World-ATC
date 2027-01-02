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
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// Full test against a real SRS server: OGMA_SRS_SERVER and OGMA_MODELS.
func TestSharedSRS(t *testing.T) {
	bin, d := os.Getenv("OGMA_SRS_SERVER"), os.Getenv("OGMA_MODELS")
	if bin == "" || d == "" {
		t.Skip("SRS server or models missing")
	}
	srv := exec.Command(bin, "--port", "5992", "--coalitionSecurity", "true")
	srv.Dir = t.TempDir()
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Process.Kill()
	time.Sleep(4 * time.Second)
	if err := voice.LoadSherpa(d + "/lib"); err != nil {
		t.Fatal(err)
	}
	syn, err := voice.NewSynth(d+"/tts", 4)
	if err != nil {
		t.Fatal(err)
	}
	rec, err := voice.NewRecognizer(d+os.Getenv("OGMA_STT"), 4)
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(t.TempDir())
	a.Syn, a.Rec = syn, rec
	a.Cfg.Shared, a.Cfg.SrsAddr, a.Cfg.Source = true, "127.0.0.1:5992", "dcs"
	a.E.WindOK, a.E.WindDir, a.E.WindKt, a.E.QNH = true, 300, 6, 1013
	a.Mu.Lock()
	a.Sharing.SetShared()
	a.Mu.Unlock()
	go a.ticks()
	type player struct {
		n   *srs.Net
		got chan string
	}
	join := func(name string, side int, unit uint32, v geo.Vec, mhz ...float64) *player {
		p := &player{got: make(chan string, 10)}
		p.n = srs.NewNet("127.0.0.1:5992", func(x srs.Talk) { p.got <- rec.Transcribe(x.Pcm, srs.Rate) })
		p.n.Pose(name, side, unit)
		var l []srs.Tuning
		for _, f := range mhz {
			l = append(l, srs.Tuning{Hz: f * 1e6, Mod: 0})
		}
		p.n.Listen(map[int][]srs.Tuning{side: l})
		go func() {
			for range time.Tick(time.Second) {
				lat, lon := geo.Batumi.Geo(v)
				a.Mu.Lock()
				a.Sharing.Put(traffic.Obs{ID: "x" + phrase.Itoa(unit), Pilot: "?" + name, Type: "F-16C_50", Lat: lat, Lon: lon, AltM: 10, AGLm: 1}, time.Now(), false)
				a.Mu.Unlock()
			}
		}()
		return p
	}
	bob := join("Viper 2-1 | Bob", 2, 101, geo.Batumi.Parking, geo.Batumi.Freqs(station.Ground)[0], 251)
	ann := join("Ann", 1, 102, geo.Batumi.Parking.Add(geo.Vec{X: 50, Y: 0}), geo.Batumi.Freqs(station.Ground)[0], geo.Batumi.AtisFreqs()[0])
	time.Sleep(4 * time.Second)
	say := func(p *player, side int, f float64, text string) {
		pcm, rate := syn.Say(text, 30, 1)
		p.n.Say(side, srs.Tuning{Hz: f * 1e6, Mod: 0}, func() []float32 { return voice.Resample(pcm, rate, srs.Rate) }, func() {}, func() {})
	}
	wait := func(p *player, want string) {
		t.Helper()
		end := time.After(25 * time.Second)
		for {
			select {
			case s := <-p.got:
				t.Logf("heard: %s", s)
				if strings.Contains(strings.ToLower(s), want) {
					return
				}
			case <-end:
				a.Mu.Lock()
				defer a.Mu.Unlock()
				t.Errorf("%q never heard; %+v; %+v", want, a.Log, a.Sharing.Sh.View())
				return
			}
		}
	}
	wait(ann, "information")
	say(bob, 2, geo.Batumi.Freqs(station.Ground)[0], "Batumi Ground, Viper two one, request start up.")
	wait(bob, "viper")
	say(ann, 1, geo.Batumi.Freqs(station.Ground)[0], "Batumi Ground, Ann, request taxi.")
	wait(ann, "holding point")
	// A person holds ground: Ogma stays silent and suggests, then speaks on request.
	a.Mu.Lock()
	a.Control.ControlCmd(`{"do":"hold","svc":"ground","on":true}`)
	n := len(a.Log)
	a.Mu.Unlock()
	say(bob, 2, geo.Batumi.Freqs(station.Ground)[0], "Batumi Ground, Viper two one, request taxi.")
	time.Sleep(9 * time.Second)
	a.Mu.Lock()
	for _, x := range a.Log[n:] {
		if x.Who == "atc" {
			t.Errorf("Ogma speaks on a held position: %s", x.Text)
		}
	}
	if len(a.Control.Desk.Asks) == 0 {
		t.Error("no suggestion")
	} else {
		k := a.Control.Desk.Asks[0]
		t.Logf("suggestion: %s, %s", k.Key, k.Text)
		if err := a.Control.ControlCmd(fmt.Sprintf(`{"do":"say","id":%d,"text":"Viper 2-1, hold position, a truck is crossing."}`, k.Id)); err != nil {
			t.Error(err)
		}
	}
	a.Mu.Unlock()
	wait(bob, "truck")
	a.Mu.Lock()
	a.Control.ControlCmd(`{"do":"hold","svc":"ground","on":false}`)
	a.Mu.Unlock()
	say(bob, 2, 251, "Fox two, fox two, splash one bandit.") // not for ATC: ignored
	time.Sleep(3 * time.Second)
	a.Mu.Lock()
	for _, x := range a.Log {
		t.Logf("%s %s [%s] %s", x.Who, x.Text, x.Note, x.Lost)
		if strings.Contains(strings.ToLower(x.Text), "splash") {
			t.Error("private message transcribed")
		}
	}
	t.Logf("%+v", a.Sharing.Sh.View())
	a.Mu.Unlock()
}
