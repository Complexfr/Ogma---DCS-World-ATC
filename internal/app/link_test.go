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
		a.Syn, a.Rec = &voice.Synth{}, &voice.Recognizer{}
		a.Cfg.Shared, a.Cfg.SrsAddr, a.Cfg.Source = true, addr, "dcs"
		a.Player, a.OwnID = fmt.Sprint("Joueur ", i+1), fmt.Sprint(100+i)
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
					lat, lon := geo.Batumi.Geo(geo.Batumi.Parking.Add(geo.Vec{X: float64(i) * 3000, Y: 0}))
					a.E.Tr.SetOwn(traffic.Obs{ID: a.OwnID, Type: "F-16C_50", Heli: true, Pilot: a.Player, Lat: lat, Lon: lon, AltM: 800, AGLm: 790}, now)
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
	who := func() (n int, x *App) {
		for _, a := range l {
			a.Mu.Lock()
			if a.Sharing.Sh != nil && a.Sharing.Sh.Active() {
				n, x = n+1, a
			}
			a.Mu.Unlock()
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
	first.Mu.Lock()
	if n, group := first.Sharing.Located(); len(n) != 2 || group {
		t.Error("players whose position is known:", n, group)
	}
	if n := len(first.E.Tr.Others); n != 2 || first.Sharing.Sh.Shared != 2 {
		t.Errorf("others' aircraft: %d, %d", n, first.Sharing.Sh.Shared)
	}
	for _, x := range first.E.Tr.Others {
		if !x.Heli {
			t.Error("the others do not know that", x.Pilot, "flies a helicopter")
		}
	}
	if p := first.Sharing.Sh.Net.Peers(); len(p) != 0 {
		t.Errorf("the other Ogmas are taken for players: %+v", p)
	}
	t.Log(first.Sharing.Sh.LinkView())
	first.Cfg.Shared = false
	first.Sharing.SetShared()
	first.Mu.Unlock()
	next := settle("relais")
	if next == first {
		t.Fatal("no takeover")
	}
	next.Mu.Lock()
	relay := false
	for _, x := range next.Log {
		relay = relay || strings.Contains(x.Text, "relais du contrôle")
	}
	if !relay {
		t.Errorf("takeover not announced: %+v", next.Log)
	}
	next.Mu.Unlock()
	// The first one comes back: it does not take control again.
	first.Mu.Lock()
	first.Cfg.Shared = true
	first.Sharing.SetShared()
	first.Mu.Unlock()
	time.Sleep(5 * time.Second)
	if x := settle("retour"); x != next {
		t.Error("the first one took control again")
	}
	if first.Mu.Lock(); !first.Standby() {
		t.Error("the first one should be waiting")
	}
	first.Mu.Unlock()
	// A plan filed in one Ogma reaches the others, then disappears.
	plan := func(a *App, arg string) {
		t.Helper()
		a.Mu.Lock()
		defer a.Mu.Unlock()
		if _, err := a.Plans.PlanCmd(arg); err != nil {
			t.Error(err)
		}
	}
	got := func(a *App) string {
		a.Mu.Lock()
		defer a.Mu.Unlock()
		var s []string
		for _, f := range a.Plans.Book.Got {
			s = append(s, f.Plan.Call+" "+f.Plan.Notes+" "+f.From)
		}
		return strings.Join(s, ",")
	}
	plan(first, `{"do":"file","plan":{"call":"Viper 2-1","map":"Caucase","dep":"Batumi","dest":"Kutaisi","notes":"été | `+strings.Repeat("x", 300)+`"}}`)
	time.Sleep(3 * time.Second)
	if s := got(next); !strings.HasPrefix(s, "Viper 2-1 été | x") || !strings.HasSuffix(s, "Joueur "+first.Player[7:]) {
		t.Errorf("plan received: %q", s)
	}
	plan(first, `{"do":"withdraw"}`)
	time.Sleep(3 * time.Second)
	if s := got(next); s != "" {
		t.Errorf("plan withdrawn but kept: %q", s)
	}
	// Someone takes a position on a waiting Ogma: it is given control.
	first.Mu.Lock()
	if err := first.Control.ControlCmd(`{"do":"hold","svc":"tower","on":true}`); err != nil {
		t.Error(err)
	}
	first.Mu.Unlock()
	time.Sleep(5 * time.Second)
	if x := settle("contrôleur"); x != first {
		t.Error("the person controlling does not have control")
	}
}
