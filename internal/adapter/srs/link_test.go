package srs

import (
	"fmt"
	"math/rand"
	"net"
	"strings"
	"testing"
	"time"
)

// The election on a slow network, with failures: never two controllers for long,
// never none for long.
func TestElection(t *testing.T) {
	for seed := range 300 {
		r := rand.New(rand.NewSource(int64(seed)))
		type node struct {
			id    string
			v     Election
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
					x.v = Election{}
					delete(past, x.id)
					continue
				}
				var l []Mate
				for _, y := range n {
					h := past[y.id]
					for i := len(h) - 1; i >= 0 && y != x; i-- {
						if now.Sub(h[i].at) >= lag {
							l = append(l, Mate{Guid: y.id, Role: h[i].role})
							break
						}
					}
				}
				x.v.Step(x.id, true, now.After(x.ready), l, false, now)
				past[x.id] = append(past[x.id], said{now, x.v.Role})
				if x.v.Role == RoleATC {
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
				t.Fatalf("seed %d, second %d: %d controllers", seed, s, lead)
			}
		}
	}
}

// A server that no longer reads anything must not hold up the lock.
func TestSRSStuck(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	n := NewGroupNet(l.Addr().String())
	defer n.Close()
	c, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	fmt.Fprintln(c, `{"MsgType":2}`)
	for end := time.Now().Add(5 * time.Second); !n.Linked(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("no link")
		}
	}
	t0 := time.Now()
	for i := range 400 {
		n.Tell(fmt.Sprint(i, strings.Repeat("x", 1<<16)), nil, time.Now())
	}
	if d := time.Since(t0); d > 3*time.Second {
		t.Errorf("lock held %v", d)
	}
}
