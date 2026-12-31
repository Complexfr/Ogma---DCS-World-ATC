package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math/rand"
	"net"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeSRS relaie l'état des clients comme le serveur SRS : liste à la
// connexion, puis seulement ce qui change.
type fakeSRS struct {
	mu sync.Mutex
	l  net.Listener
	cl map[string]*srsPeer
	to map[string]net.Conn
}

func newFakeSRS(t *testing.T) *fakeSRS {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &fakeSRS{l: l, cl: map[string]*srsPeer{}, to: map[string]net.Conn{}}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go s.serve(c)
		}
	}()
	return s
}

func (s *fakeSRS) cast(m srsMsg) {
	b, _ := json.Marshal(m)
	for _, c := range s.to {
		c.SetWriteDeadline(time.Now().Add(time.Second))
		c.Write(append(b, '\n'))
	}
}

func (s *fakeSRS) serve(c net.Conn) {
	id := ""
	sc := bufio.NewScanner(c)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		var m srsMsg
		if json.Unmarshal(sc.Bytes(), &m) != nil || m.Client == nil {
			continue
		}
		s.mu.Lock()
		id = m.Client.ClientGuid
		old := s.cl[id]
		s.cl[id], s.to[id] = m.Client, c
		switch m.MsgType {
		case msgSync:
			var l []*srsPeer
			for _, p := range s.cl {
				l = append(l, p)
			}
			b, _ := json.Marshal(srsMsg{MsgType: msgSync, Clients: l})
			c.Write(append(b, '\n'))
			s.cast(srsMsg{MsgType: msgRadio, Client: m.Client})
		case msgUpdate:
			if old != nil && old.Seat == m.Client.Seat && fmt.Sprint(old.Pos) == fmt.Sprint(m.Client.Pos) {
				break
			}
			p := *m.Client
			p.RadioInfo = nil
			s.cast(srsMsg{MsgType: msgUpdate, Client: &p})
		case msgRadio:
			s.cast(srsMsg{MsgType: msgRadio, Client: m.Client})
		}
		s.mu.Unlock()
	}
	s.mu.Lock()
	if p := s.cl[id]; p != nil {
		delete(s.cl, id)
		delete(s.to, id)
		s.cast(srsMsg{MsgType: msgLeave, Client: p})
	}
	s.mu.Unlock()
}

// Trois Ogma sur le même serveur SRS : un seul contrôle, il voit les avions des
// autres, et un autre prend le relais quand il s'arrête.
func TestLinkedOgmas(t *testing.T) {
	addr := ""
	if bin := os.Getenv("OGMA_SRS_SERVER"); bin != "" { // vrai serveur SRS
		srv := exec.Command(bin, "--port", "5993")
		srv.Dir = t.TempDir()
		if err := srv.Start(); err != nil {
			t.Fatal(err)
		}
		defer func() { srv.Process.Kill(); srv.Wait() }()
		addr = "127.0.0.1:5993"
		time.Sleep(12 * time.Second)
	} else {
		addr = newFakeSRS(t).l.Addr().String()
	}
	stop := make(chan struct{})
	defer close(stop)
	var l []*App
	for i := range 3 {
		a := newApp(t.TempDir())
		a.syn, a.rec = &Synth{}, &Recognizer{}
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
					lat, lon := batumi.Geo(batumi.Parking.Add(Vec{float64(i) * 3000, 0}))
					a.e.Tr.SetOwn(Obs{ID: a.ownID, Type: "F-16C_50", Pilot: a.player, Lat: lat, Lon: lon, AltM: 800, AGLm: 790}, now)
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
		t.Fatalf("%s : %d Ogma contrôlent", what, n)
		return nil
	}
	first := settle("départ")
	first.mu.Lock()
	if n := len(first.e.Tr.Others); n != 2 || first.sh.shared != 2 {
		t.Errorf("avions des autres : %d, %d", n, first.sh.shared)
	}
	if p := first.sh.net.Peers(); len(p) != 0 {
		t.Errorf("les autres Ogma sont pris pour des joueurs : %+v", p)
	}
	t.Log(first.sh.linkView())
	first.cfg.Shared = false
	first.setShared()
	first.mu.Unlock()
	next := settle("relais")
	if next == first {
		t.Fatal("pas de relais")
	}
	next.mu.Lock()
	relay := false
	for _, x := range next.log {
		relay = relay || strings.Contains(x.Text, "relais du contrôle")
	}
	if !relay {
		t.Errorf("relais non annoncé : %+v", next.log)
	}
	next.mu.Unlock()
	// Le premier revient : il ne reprend pas la main.
	first.mu.Lock()
	first.cfg.Shared = true
	first.setShared()
	first.mu.Unlock()
	time.Sleep(5 * time.Second)
	if x := settle("retour"); x != next {
		t.Error("le premier a repris la main")
	}
	if first.mu.Lock(); !first.standby() {
		t.Error("le premier devrait attendre")
	}
	first.mu.Unlock()
	// Un plan déposé dans un Ogma arrive dans les autres, puis disparaît.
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
		t.Errorf("plan reçu : %q", s)
	}
	plan(first, `{"do":"withdraw"}`)
	time.Sleep(3 * time.Second)
	if s := got(next); s != "" {
		t.Errorf("plan retiré mais gardé : %q", s)
	}
	// Quelqu'un prend une position sur un Ogma en attente : il reçoit la main.
	first.mu.Lock()
	if err := first.controlCmd(`{"do":"hold","svc":"tower","on":true}`); err != nil {
		t.Error(err)
	}
	first.mu.Unlock()
	time.Sleep(5 * time.Second)
	if x := settle("contrôleur"); x != first {
		t.Error("la personne qui contrôle n'a pas la main")
	}
}

// L'élection sur un réseau lent, avec des pannes : jamais deux contrôleurs
// longtemps, jamais aucun longtemps.
func TestElection(t *testing.T) {
	for seed := range 300 {
		r := rand.New(rand.NewSource(int64(seed)))
		type node struct {
			id    string
			v     election
			up    bool
			ready time.Time
		}
		now := time.Unix(1e9, 0)
		n := make([]*node, 2+r.Intn(4))
		for i := range n {
			n[i] = &node{id: fmt.Sprint(i), up: true, ready: now.Add(time.Duration(r.Intn(20)) * time.Second)}
		}
		type said struct {
			at   time.Time
			role string
		}
		past := map[string][]said{}
		lag := time.Duration(r.Intn(1500)) * time.Millisecond
		two, none := 0, 0
		for s := range 600 {
			now = now.Add(time.Second)
			if s%120 == 60 {
				n[r.Intn(len(n))].up = r.Intn(3) > 0
			}
			lead := 0
			for _, x := range n {
				if !x.up {
					x.v = election{}
					delete(past, x.id)
					continue
				}
				var l []mate
				for _, y := range n {
					h := past[y.id]
					for i := len(h) - 1; i >= 0 && y != x; i-- {
						if now.Sub(h[i].at) >= lag {
							l = append(l, mate{guid: y.id, role: h[i].role})
							break
						}
					}
				}
				x.v.step(x.id, true, now.After(x.ready), l, false, now)
				past[x.id] = append(past[x.id], said{now, x.v.role})
				if x.v.role == roleATC {
					lead++
				}
			}
			if two++; lead < 2 {
				two = 0
			}
			able := false
			for _, x := range n {
				able = able || x.up && now.Sub(x.ready) > 0
			}
			if none++; lead > 0 || !able {
				none = 0
			}
			if two > 4 || none > 20 {
				t.Fatalf("graine %d, seconde %d : %d contrôleurs", seed, s, lead)
			}
		}
	}
}

// Un serveur qui ne lit plus rien ne doit pas retenir le verrou.
func TestSRSStuck(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	n := newGroupNet(l.Addr().String())
	defer n.Close()
	c, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	fmt.Fprintln(c, `{"MsgType":2}`)
	for end := time.Now().Add(5 * time.Second); !n.linked(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("pas de liaison")
		}
	}
	t0 := time.Now()
	for i := range 400 {
		n.tell(fmt.Sprint(i, strings.Repeat("x", 1<<16)), nil, time.Now())
	}
	if d := time.Since(t0); d > 3*time.Second {
		t.Errorf("verrou tenu %v", d)
	}
}
