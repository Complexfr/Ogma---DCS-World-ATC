package app

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"ogma/internal/adapter/voice"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/traffic"
	"ogma/internal/testkit"
)

// Three Ogmas on the same SRS server: only one controls, it sees the others'
// aircraft, and another takes over when it stops.
func TestLinkedOgmas(t *testing.T) {
	addr := ""
	if bin := os.Getenv("OGMA_SRS_SERVER"); bin != "" { // real SRS server
		srv := exec.Command(bin, "--port", "5993")
		srv.Dir = t.TempDir()
		if err := srv.Start(); err != nil {
			t.Fatal(err)
		}
		defer func() { srv.Process.Kill(); srv.Wait() }()
		addr = "127.0.0.1:5993"
		time.Sleep(12 * time.Second)
	} else {
		addr = testkit.NewFakeSRS(t).Addr
	}
	stop := make(chan struct{})
	defer close(stop)
	var l []*App
	for i := range 3 {
		a := newApp(t.TempDir())
		a.syn, a.rec = &voice.Synth{}, &voice.Recognizer{}
		a.cfg.Shared, a.cfg.SrsAddr, a.cfg.Source = true, addr, "dcs"
		a.player, a.ownID = fmt.Sprint("Joueur ", i+1), fmt.Sprint(100+i)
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
					lat, lon := geo.Batumi.Geo(geo.Batumi.Parking.Add(geo.Vec{X: float64(i) * 3000, Y: 0}))
					a.e.Tr.SetOwn(traffic.Obs{ID: a.ownID, Type: "F-16C_50", Pilot: a.player, Lat: lat, Lon: lon, AltM: 800, AGLm: 790}, now)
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
	who := func() (n int, x *App) {
		for _, a := range l {
			a.mu.Lock()
			if a.sh != nil && a.sh.active() {
				n, x = n+1, a
			}
			a.mu.Unlock()
		}
		return
	}
	settle := func(what string) *App {
		t.Helper()
		var x *App
		for range 100 {
			time.Sleep(200 * time.Millisecond)
			if n, a := who(); n == 1 && a == x && x != nil {
				time.Sleep(3 * time.Second) // stable
				if n, b := who(); n == 1 && b == a {
					return a
				}
			} else {
				x = a
			}
		}
		n, _ := who()
		t.Fatalf("%s: %d Ogmas controlling", what, n)
		return nil
	}
	first := settle("départ")
	first.mu.Lock()
	if n := len(first.e.Tr.Others); n != 2 || first.sh.shared != 2 {
		t.Errorf("others' aircraft: %d, %d", n, first.sh.shared)
	}
	if p := first.sh.net.Peers(); len(p) != 0 {
		t.Errorf("the other Ogmas are taken for players: %+v", p)
	}
	t.Log(first.sh.linkView())
	first.cfg.Shared = false
	first.setShared()
	first.mu.Unlock()
	next := settle("relais")
	if next == first {
		t.Fatal("no takeover")
	}
	next.mu.Lock()
	relay := false
	for _, x := range next.log {
		relay = relay || strings.Contains(x.Text, "relais du contrôle")
	}
	if !relay {
		t.Errorf("takeover not announced: %+v", next.log)
	}
	next.mu.Unlock()
	// The first one comes back: it does not take control again.
	first.mu.Lock()
	first.cfg.Shared = true
	first.setShared()
	first.mu.Unlock()
	time.Sleep(5 * time.Second)
	if x := settle("retour"); x != next {
		t.Error("the first one took control again")
	}
	if first.mu.Lock(); !first.standby() {
		t.Error("the first one should be waiting")
	}
	first.mu.Unlock()
	// A plan filed in one Ogma reaches the others, then disappears.
	plan := func(a *App, arg string) {
		t.Helper()
		a.mu.Lock()
		defer a.mu.Unlock()
		if _, err := a.planCmd(arg); err != nil {
			t.Error(err)
		}
	}
	got := func(a *App) string {
		a.mu.Lock()
		defer a.mu.Unlock()
		var s []string
		for _, f := range a.plans.Got {
			s = append(s, f.Plan.Call+" "+f.Plan.Notes+" "+f.From)
		}
		return strings.Join(s, ",")
	}
	plan(first, `{"do":"file","plan":{"call":"Viper 2-1","map":"Caucase","dep":"Batumi","dest":"Kutaisi","notes":"été | `+strings.Repeat("x", 300)+`"}}`)
	time.Sleep(3 * time.Second)
	if s := got(next); !strings.HasPrefix(s, "Viper 2-1 été | x") || !strings.HasSuffix(s, "Joueur "+first.player[7:]) {
		t.Errorf("plan received: %q", s)
	}
	plan(first, `{"do":"withdraw"}`)
	time.Sleep(3 * time.Second)
	if s := got(next); s != "" {
		t.Errorf("plan withdrawn but kept: %q", s)
	}
	// Someone takes a position on a waiting Ogma: it is given control.
	first.mu.Lock()
	if err := first.controlCmd(`{"do":"hold","svc":"tower","on":true}`); err != nil {
		t.Error(err)
	}
	first.mu.Unlock()
	time.Sleep(5 * time.Second)
	if x := settle("contrôleur"); x != first {
		t.Error("the person controlling does not have control")
	}
}
