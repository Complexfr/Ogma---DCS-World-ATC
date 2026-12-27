package main

import (
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"
)

// step0341 est l'élection telle que la 0.34.1 la faisait, recopiée pour vérifier
// que les versions mélangées s'entendent.
func (v *election) step0341(me string, on, ready bool, l []mate, old bool, now time.Time) (took, relay bool) {
	if !on {
		v.role, v.since = "", time.Time{}
		return
	}
	if v.since.IsZero() {
		v.since = now
	}
	mine := roleBusy
	if ready {
		mine = roleReady
		if v.host {
			mine = roleHost
		}
		if v.want {
			mine = roleWant
		}
	}
	// Une personne qui contrôle passe avant l'hôte de la partie, et lui avant les autres.
	asked := slices.ContainsFunc(l, func(m mate) bool {
		return m.role == roleWant && (!v.want || m.guid < me) || m.role == roleHost && !v.want && (!v.host || m.guid < me)
	})
	i := slices.IndexFunc(l, func(m mate) bool { return m.role == roleATC })
	if v.role == roleATC {
		// Deux à la fois : le premier dans l'ordre des identifiants garde la main.
		// Une personne qui veut contrôler passe avant un Ogma seul.
		if ready && (i < 0 || me < l[i].guid) && (v.want || !asked) {
			return
		}
		v.role, v.since = mine, now
	}
	v.role, v.old = mine, false
	switch {
	case i >= 0:
		v.lead, v.since = l[i].name(), now
	case old:
		v.old, v.lead, v.since = true, "", now
	case asked:
		v.since = now
	case v.want || v.host:
		took = now.Sub(v.since) >= linkWait
	case !ready || slices.ContainsFunc(l, func(m mate) bool { return m.role == roleReady && m.guid < me }):
		// Un autre passe avant nous. Il a le temps de se déclarer, pas plus.
		if ready && now.Sub(v.since) > 3*linkWait {
			took = true
		}
	case now.Sub(v.since) >= linkWait:
		took = true
	}
	if took {
		relay = v.lead != ""
		v.role, v.lead = roleATC, ""
	}
	return
}

func TestElectionVersions(t *testing.T) {
	for seed := range 600 {
		r := rand.New(rand.NewSource(int64(seed)))
		type node struct {
			id, ver string
			v       election
			up      bool
			ready   time.Time
		}
		now := time.Unix(1e9, 0)
		n := make([]*node, 2+r.Intn(4))
		for i := range n {
			n[i] = &node{id: fmt.Sprint(i), ver: []string{"", "", "0.34.3", "0.35.0"}[r.Intn(4)], up: true, ready: now.Add(time.Duration(r.Intn(20)) * time.Second)}
		}
		if x := n[r.Intn(len(n))]; r.Intn(3) == 0 { // une personne ou l'hôte
			x.v.want, x.v.host = r.Intn(2) == 0, true
		}
		type said struct {
			at    time.Time
			role  string
			claim bool
		}
		past := map[string][]said{}
		lag := time.Duration(r.Intn(1500)) * time.Millisecond
		two, none, calm, turns, last := 0, 0, 0, 0, ""
		for s := range 400 {
			now = now.Add(time.Second)
			if calm++; s%100 == 60 {
				x := n[r.Intn(len(n))]
				if was := x.up; true {
					if x.up = r.Intn(3) > 0; x.up != was {
						calm, turns = 0, 0
					}
				}
			}
			lead := []*node{}
			for _, x := range n {
				if !x.up {
					x.v = election{want: x.v.want, host: x.v.host}
					delete(past, x.id)
					continue
				}
				var l []mate
				for _, y := range n {
					h := past[y.id]
					for i := len(h) - 1; i >= 0 && y != x; i-- {
						if now.Sub(h[i].at) >= lag {
							l = append(l, mate{guid: y.id, role: h[i].role, ver: y.ver, claim: h[i].claim})
							break
						}
					}
				}
				if x.ver == "" {
					x.v.step0341(x.id, true, now.After(x.ready), l, false, now)
				} else {
					x.v.ver = x.ver
					x.v.step(x.id, true, now.After(x.ready), l, false, now)
				}
				past[x.id] = append(past[x.id], said{now, x.v.role, x.v.claim})
				if x.v.role == roleATC {
					lead = append(lead, x)
				}
			}
			if two++; len(lead) < 2 {
				two = 0
			}
			able, best, special := false, "", false
			for _, x := range n {
				if x.up && now.Sub(x.ready) > 0 {
					able = true
					special = special || x.v.want || x.v.host
					if x.ver != "" && (best == "" || newer(x.ver, best)) {
						best = x.ver
					}
				}
			}
			if none++; len(lead) > 0 || !able {
				none = 0
			}
			if two > 5 || none > 25 {
				t.Fatalf("graine %d, seconde %d : %d contrôleurs", seed, s, len(lead))
			}
			if len(lead) == 1 && lead[0].id != last {
				last = lead[0].id
				if turns++; turns > 6 {
					t.Fatalf("graine %d, seconde %d : le contrôle ne se fixe pas", seed, s)
				}
			}
			if s > 60 && calm > 35 && len(lead) == 1 && !special && lead[0].ver != best {
				t.Fatalf("graine %d, seconde %d : contrôle en %q au lieu de %q", seed, s, lead[0].ver, best)
			}
			if s > 60 && calm > 35 && len(lead) == 1 && special && !lead[0].v.want && !lead[0].v.host {
				t.Fatalf("graine %d, seconde %d : la personne ou l'hôte n'a pas la main", seed, s)
			}
		}
	}
}

// Un ami contrôle avec une ancienne version, entière et dans son propre
// processus (OGMA_OLD). Le nouvel Ogma prend la main et l'appel est entendu.
func TestOldLead(t *testing.T) {
	bin := os.Getenv("OGMA_OLD")
	if bin == "" {
		t.Skip()
	}
	addr := newFakeSRS(t).l.Addr().String()
	old := exec.Command(bin, "-test.run", "TestZPeer", "-test.v")
	old.Env = append(os.Environ(), "OGMA_ADDR="+addr)
	var out strings.Builder
	old.Stdout = &out
	if err := old.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { old.Process.Kill(); old.Wait(); t.Log(out.String()) }()
	time.Sleep(8 * time.Second) // l'ancien contrôle déjà

	sy := fieldNamed("Syrie", "Ramat David")
	a := newApp(t.TempDir())
	a.syn, a.rec, a.speech = &Synth{}, &Recognizer{}, make(chan speech, 200)
	a.cfg.Shared, a.cfg.Group, a.cfg.SrsAddr, a.cfg.Source, a.cfg.RealFreq = true, true, addr, "dcs", true
	a.cfg.GroupCode, a.cfg.Callsign, a.player, a.ownID, a.e.Slips = "ABCDE-FGHIJ", "Nomad 1-1", "Moi", "501", false
	a.e.SetField(sy)
	a.mu.Lock()
	a.setShared()
	a.mu.Unlock()
	live := func(d time.Duration) {
		for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
			now := time.Now()
			a.mu.Lock()
			lat, lon := sy.Geo(sy.Center().Add(Vec{300, 200}))
			a.radios, a.radiosAt = []cockpitRadio{{Name: "C", MHz: 118.8, On: true}}, now
			a.e.Tr.SetOwn(Obs{ID: "501", Type: "Su-25", Pilot: "Moi", Lat: lat, Lon: lon, AltM: 10, AGLm: 1}, now)
			a.sh.tick(now)
			a.mu.Unlock()
		}
	}
	live(15 * time.Second)
	a.mu.Lock()
	if !a.sh.active() {
		t.Error("l'ancien Ogma garde la main :", a.sh.linkView())
	}
	a.mu.Unlock()
	a.hear("Ramat David Ground, Nomad 1-1, radio check", "essai")
	live(3 * time.Second)
	a.mu.Lock()
	defer a.mu.Unlock()
	said, told := false, false
	for _, l := range a.log {
		t.Log(l.Who, l.Text, l.Lost)
		said = said || l.Who == "atc" && strings.Contains(l.Text, "Ramat David Ground")
		told = told || strings.Contains(l.Text, "plus ancien")
	}
	if !said || !told {
		t.Error("réponse :", said, "version signalée :", told)
	}
	a.cfg.Shared = false
	a.setShared()
}
