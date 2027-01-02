package app

import (
	"strings"
	"testing"
	"time"

	"ogma/internal/adapter/srs"
	"ogma/internal/app/core"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
	"ogma/internal/testkit"
)

// A player calls ATC on an SRS server: Ogma hears them, answers on their frequency, and
// leaves alone what is said elsewhere. The voice really goes through the network;
// TestSharedSRS does the same with the real server and the real voices. With the race
// detector, run it through tools/check, which excuses the voice codec from the pointer checks.
func TestSharedVoice(t *testing.T) {
	server := testkit.NewFakeSRS(t)
	a, s, u, _ := inFlight(t)
	a.Cfg.Shared, a.Cfg.SrsManual, a.Cfg.SrsAddr = true, true, server.Addr
	a.Under(a.Sharing.SetShared)
	a.Life.Go(a.ticks)
	defer a.Under(a.Sharing.Leave)
	soon(t, "Ogma controls", func() bool { return core.Locked(a.State, func() bool { return !a.Standby() }) })

	got := make(chan srs.Talk, 20)
	bob := srs.NewNet(server.Addr, func(x srs.Talk) { got <- x })
	defer bob.Close()
	ground := srs.Tuning{Hz: geo.Batumi.Freqs(station.Ground)[0] * 1e6}
	private := srs.Tuning{Hz: 251.5e6}
	bob.Pose("Viper 2-1 | Bob", 2, 101)
	bob.Listen(map[int][]srs.Tuning{2: {ground, private}})
	lat, lon := geo.Batumi.Geo(geo.Batumi.Parking)
	seen := func() {
		a.Under(func() {
			a.Sharing.Put(traffic.Obs{ID: "x101", Pilot: "?Bob", Type: "F-16C_50", Lat: lat, Lon: lon, AltM: 10, AGLm: 1}, time.Now(), false)
		})
	}
	soon(t, "Bob is seen on the server", func() bool {
		seen()
		return core.Locked(a.State, func() bool { return len(a.Sharing.Sh.Net.Peers()) > 0 })
	})
	say := func(on srs.Tuning, text string) {
		seen()
		u.text = text
		done := make(chan bool)
		var steps []string // in the order of the queue, one at a time
		bob.Say(2, on, func() []float32 { steps = append(steps, "ready"); return make([]float32, srs.Rate) },
			func() { steps = append(steps, "heard") }, func() { steps = append(steps, "over"); close(done) })
		select {
		case <-done:
		case <-time.After(20 * time.Second):
			t.Fatal("the message does not leave")
		}
		if s := strings.Join(steps, " "); s != "ready heard over" {
			t.Errorf("order: %s", s)
		}
	}
	say(private, "fox two, splash one bandit")
	time.Sleep(700 * time.Millisecond)
	say(ground, "Batumi Ground, Viper 2-1, radio check")
	soon(t, "ATC answers Bob", func() bool { return s.has("five by five") })
	select {
	case x := <-got:
		if len(x.On) != 1 || x.On[0] != ground || len(x.Pcm) == 0 {
			t.Errorf("answer on %v, %d samples", x.On, len(x.Pcm))
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Bob hears nothing")
	}
	a.Under(func() {
		for _, x := range a.Log {
			if strings.Contains(x.Text, "splash") {
				t.Error("a private message is written down:", x)
			}
		}
	})
}
