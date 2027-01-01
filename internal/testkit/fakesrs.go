package testkit

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sync"
	"testing"
	"time"
)

// fakeSRS relays client state like the SRS server: full list on connection, then
// only what changes. It also relays the voice, to every client. It knows the messages of SRS, not the code under test.
type fakeSRS struct {
	Addr string
	mu   sync.Mutex
	cl   map[string]map[string]any
	to   map[string]net.Conn
}

func NewFakeSRS(t *testing.T) *fakeSRS {
	l, u := samePort(t)
	s := &fakeSRS{Addr: l.Addr().String(), cl: map[string]map[string]any{}, to: map[string]net.Conn{}}
	t.Cleanup(func() { l.Close(); u.Close() })
	go relay(u)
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

// samePort opens one port for the data (TCP) and the voice (UDP), like SRS. Windows reserves blocks of
// ports for one of the two only, so a port that is free for one may be refused for the other: try again.
func samePort(t *testing.T) (net.Listener, net.PacketConn) {
	var last error
	for range 50 {
		u, err := net.ListenPacket("udp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		l, err := net.Listen("tcp", u.LocalAddr().String())
		if err == nil {
			return l, u
		}
		u.Close()
		last = err
	}
	t.Fatal(last)
	return nil, nil
}

// relay sends each voice packet to the other clients. A client makes itself known with a
// packet that only holds its identifier.
func relay(u net.PacketConn) {
	known, b := map[string]net.Addr{}, make([]byte, 1<<16)
	for {
		n, from, err := u.ReadFrom(b)
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil { // Windows reports here that a client has left
			continue
		}
		known[from.String()] = from
		if n <= 22 {
			continue
		}
		for k, to := range known {
			if k != from.String() {
				u.WriteTo(b[:n], to)
			}
		}
	}
}

// Join adds a player already connected.
func (s *fakeSRS) Join(peer any) {
	b, _ := json.Marshal(peer)
	var p map[string]any
	json.Unmarshal(b, &p)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cl[fmt.Sprint(p["ClientGuid"])] = p
}

// Present counts the clients connected.
func (s *fakeSRS) Present() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.to)
}

func (s *fakeSRS) cast(kind int, client map[string]any) {
	b, _ := json.Marshal(map[string]any{"MsgType": kind, "Client": client, "Version": ""})
	for _, c := range s.to {
		c.SetWriteDeadline(time.Now().Add(time.Second))
		c.Write(append(b, '\n'))
	}
}

func (s *fakeSRS) serve(c net.Conn) {
	const update, list, radio, leave = 0, 2, 3, 5 // message types
	id := ""
	sc := bufio.NewScanner(c)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		var m struct {
			MsgType int
			Client  map[string]any
		}
		if json.Unmarshal(sc.Bytes(), &m) != nil || m.Client == nil {
			continue
		}
		s.mu.Lock()
		id = fmt.Sprint(m.Client["ClientGuid"])
		old := s.cl[id]
		s.cl[id], s.to[id] = m.Client, c
		switch m.MsgType {
		case list:
			var l []map[string]any
			for _, p := range s.cl {
				l = append(l, p)
			}
			b, _ := json.Marshal(map[string]any{"MsgType": list, "Clients": l, "Version": ""})
			c.Write(append(b, '\n'))
			s.cast(radio, m.Client)
		case update:
			if old != nil && old["Seat"] == m.Client["Seat"] && fmt.Sprint(old["LatLngPosition"]) == fmt.Sprint(m.Client["LatLngPosition"]) {
				break
			}
			p := map[string]any{}
			for k, v := range m.Client {
				p[k] = v
			}
			p["RadioInfo"] = nil
			s.cast(update, p)
		case radio:
			s.cast(radio, m.Client)
		}
		s.mu.Unlock()
	}
	s.mu.Lock()
	if p := s.cl[id]; p != nil {
		delete(s.cl, id)
		delete(s.to, id)
		s.cast(leave, p)
	}
	s.mu.Unlock()
}
