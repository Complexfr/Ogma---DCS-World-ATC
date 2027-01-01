package srs

import (
	"fmt"
	"math/rand"
	"slices"
	"testing"
	"time"

	"ogma/internal/adapter/online"
	"ogma/internal/config"
)

// step0341 is the election as 0.34.1 did it, copied here to check that mixed
// versions get along.
func step0341(v *Election, me string, on, ready bool, l []Mate, old bool, now time.Time) (took, relay bool) {
	if !on {
		v.Role, v.since = "", time.Time{}
		return
	}
	if v.since.IsZero() {
		v.since = now
	}
	mine := RoleBusy
	if ready {
		mine = RoleReady
		if v.Host {
			mine = roleHost
		}
		if v.Want {
			mine = roleWant
		}
	}
	// A person who controls comes before the game host, and the host before the others.
	asked := slices.ContainsFunc(l, func(m Mate) bool {
		return m.Role == roleWant && (!v.Want || m.Guid < me) || m.Role == roleHost && !v.Want && (!v.Host || m.Guid < me)
	})
	i := slices.IndexFunc(l, func(m Mate) bool { return m.Role == RoleATC })
	if v.Role == RoleATC {
		// Two at once: the first in identifier order keeps control. A person who wants to
		// control comes before an Ogma on its own.
		if ready && (i < 0 || me < l[i].Guid) && (v.Want || !asked) {
			return
		}
		v.Role, v.since = mine, now
	}
	v.Role, v.Old = mine, false
	switch {
	case i >= 0:
		v.Lead, v.since = l[i].Name(), now
	case old:
		v.Old, v.Lead, v.since = true, "", now
	case asked:
		v.since = now
	case v.Want || v.Host:
		took = now.Sub(v.since) >= config.Srs.LinkWait
	case !ready || slices.ContainsFunc(l, func(m Mate) bool { return m.Role == RoleReady && m.Guid < me }):
		// Another one comes before us. It has time to declare itself, no more.
		if ready && now.Sub(v.since) > 3*config.Srs.LinkWait {
			took = true
		}
	case now.Sub(v.since) >= config.Srs.LinkWait:
		took = true
	}
	if took {
		relay = v.Lead != ""
		v.Role, v.Lead = RoleATC, ""
	}
	return
}

func TestElectionVersions(t *testing.T) {
	for seed := range 600 {
		r := rand.New(rand.NewSource(int64(seed)))
		type node struct {
			id, ver string
			v       Election
			up      bool
			ready   time.Time
		}
		now := time.Unix(1e9, 0)
		n := make([]*node, 2+r.Intn(4))
		for i := range n {
			n[i] = &node{id: fmt.Sprint(i), ver: []string{"", "", "0.34.3", "0.35.0"}[r.Intn(4)], up: true, ready: now.Add(time.Duration(r.Intn(20)) * time.Second)}
		}
		if x := n[r.Intn(len(n))]; r.Intn(3) == 0 { // a person or the host
			x.v.Want, x.v.Host = r.Intn(2) == 0, true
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
					x.v = Election{Want: x.v.Want, Host: x.v.Host}
					delete(past, x.id)
					continue
				}
				var l []Mate
				for _, y := range n {
					h := past[y.id]
					for i := len(h) - 1; i >= 0 && y != x; i-- {
						if now.Sub(h[i].at) >= lag {
							l = append(l, Mate{Guid: y.id, Role: h[i].role, Ver: y.ver, Claim: h[i].claim})
							break
						}
					}
				}
				if x.ver == "" {
					step0341(&x.v, x.id, true, now.After(x.ready), l, false, now)
				} else {
					x.v.Ver = x.ver
					x.v.Step(x.id, true, now.After(x.ready), l, false, now)
				}
				past[x.id] = append(past[x.id], said{now, x.v.Role, x.v.Claim})
				if x.v.Role == RoleATC {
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
					special = special || x.v.Want || x.v.Host
					if x.ver != "" && (best == "" || online.Newer(x.ver, best)) {
						best = x.ver
					}
				}
			}
			if none++; len(lead) > 0 || !able {
				none = 0
			}
			if two > 5 || none > 25 {
				t.Fatalf("seed %d, second %d: %d controllers", seed, s, len(lead))
			}
			if len(lead) == 1 && lead[0].id != last {
				last = lead[0].id
				if turns++; turns > 6 {
					t.Fatalf("seed %d, second %d: control does not settle", seed, s)
				}
			}
			if s > 60 && calm > 35 && len(lead) == 1 && !special && lead[0].ver != best {
				t.Fatalf("seed %d, second %d: control in %q instead of %q", seed, s, lead[0].ver, best)
			}
			if s > 60 && calm > 35 && len(lead) == 1 && special && !lead[0].v.Want && !lead[0].v.Host {
				t.Fatalf("seed %d, second %d: the person or the host is not in control", seed, s)
			}
		}
	}
}
