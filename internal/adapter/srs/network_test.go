package srs

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"runtime"
	"strings"
	"testing"
	"time"
)

// connected waits for the state of the connection to the server.
func connected(t *testing.T, n *Net, want bool) {
	t.Helper()
	for end := time.Now().Add(8 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if ok, _ := n.State(); ok == want {
			return
		}
		if time.Now().After(end) {
			_, err := n.State()
			t.Fatalf("connected: still %t (%s)", !want, err)
		}
	}
}

// A server that sends anything, cuts the connection, then comes back.
func TestSRSBadServer(t *testing.T) {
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
	for _, x := range []string{"", "\x00\xff\xfe", "null", "[]", "{", `{"MsgType":"2"}`, `{"MsgType":99}`, `{"MsgType":3}`, `{"MsgType":5}`, `{"MsgType":0,"Client":null}`,
		`{"MsgType":2,"Clients":[null,{},{"ClientGuid":"a","Name":"Bob","RadioInfo":null}]}`, `{"MsgType":0,"Client":{"ClientGuid":"b","RadioInfo":{"radios":[null]}}}`} {
		fmt.Fprintln(c, x)
	}
	connected(t, n, true)
	io.WriteString(c, `{"MsgType":2,"Clients":[{"ClientGuid":"half`) // cut in the middle of a message
	c.Close()
	connected(t, n, false)
	if c, err = l.Accept(); err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	line, err := bufio.NewReader(c).ReadBytes('\n')
	var m srsMsg
	if err != nil || json.Unmarshal(line, &m) != nil || m.MsgType != msgSync || m.Client == nil {
		t.Fatalf("no greeting after the return: %s, %v", line, err)
	}
	fmt.Fprintln(c, `{"MsgType":2}`)
	connected(t, n, true)
}

func TestSRSAbsent(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	at := l.Addr().String()
	l.Close()
	n := NewNet(at, func(Talk) {})
	defer n.Close()
	for end := time.Now().Add(8 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if ok, why := n.State(); !ok && strings.Contains(why, "injoignable") {
			break
		}
		if time.Now().After(end) {
			t.Fatal("the player is not told why")
		}
	}
}

// Voice reaches the link between friends, although it asks for none: nothing must break.
func TestSRSVoiceToLink(t *testing.T) {
	n := &Net{Clients: map[string]*Peer{}, seen: map[string]time.Time{}, Stop: make(chan struct{}), Kick: make(chan struct{}, 1)}
	n.link = &srsConn{net: n, guid: newGuid()}
	n.voicePacket(encodeVoice(voicePacket{audio: []byte{1, 2, 3}, on: []Tuning{{Hz: 251e6}}, num: 1, guid: newGuid()}))
	if len(n.rx) != 0 {
		t.Error("voice kept, although nobody reads it")
	}
}

// Closing gives back every goroutine and every port.
func TestSRSClose(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	before := runtime.NumGoroutine()
	n := NewNet(l.Addr().String(), func(Talk) {})
	var open []net.Conn
	for range 2 { // voice and link
		c, err := l.Accept()
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintln(c, `{"MsgType":2}`)
		open = append(open, c)
	}
	connected(t, n, true)
	n.Close()
	n.Close() // twice does no harm
	for end := time.Now().Add(5 * time.Second); runtime.NumGoroutine() > before; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			b := make([]byte, 1<<16)
			t.Fatalf("%d goroutines, %d before:\n%s", runtime.NumGoroutine(), before, b[:runtime.Stack(b, true)])
		}
	}
	for _, c := range open {
		c.SetReadDeadline(time.Now().Add(2 * time.Second))
		if _, err := io.Copy(io.Discard, c); err != nil && !strings.Contains(err.Error(), "reset") {
			t.Error("connection left open: ", err)
		}
		c.Close()
	}
}

// Closing while an answer is being prepared: once ready, it does not connect to the server
// again.
func TestSRSCloseSpeaking(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	n := NewNet(l.Addr().String(), func(Talk) {})
	for range 2 { // voice and link
		c, err := l.Accept()
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
	}
	preparing, ready, over := make(chan bool), make(chan bool), make(chan bool)
	n.Say(1, Tuning{Hz: 251e6}, func() []float32 { // no connection for this side yet
		close(preparing)
		<-ready
		return make([]float32, Rate)
	}, func() { t.Error("heard after closing") }, func() { close(over) })
	<-preparing
	n.Close()
	close(ready)
	<-over
	l.(*net.TCPListener).SetDeadline(time.Now().Add(300 * time.Millisecond))
	if c, err := l.Accept(); err == nil {
		c.Close()
		t.Error("connected again after closing")
	}
}

// A connection that starts just after closing does not reach the server.
func TestSRSCloseStarting(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	n := &Net{addr: l.Addr().String(), Stop: make(chan struct{})}
	n.Close()
	(&srsConn{net: n, guid: newGuid()}).run()
	l.(*net.TCPListener).SetDeadline(time.Now().Add(100 * time.Millisecond))
	if c, err := l.Accept(); err == nil {
		c.Close()
		t.Error("connected after closing")
	}
}

// Any player of the server can send these packets.
func FuzzVoice(f *testing.F) {
	guid := newGuid()
	good := encodeVoice(voicePacket{audio: []byte{0xf8, 0xff, 0xfe}, on: []Tuning{{Hz: 251e6}, {Hz: 124e6, Mod: 1}}, unit: 7, num: 3, guid: guid})
	f.Add(good)
	f.Add(good[:len(good)-1])
	f.Add([]byte{})
	f.Add(make([]byte, 63))
	f.Fuzz(func(t *testing.T, b []byte) {
		v, ok := decodeVoice(b)
		if ok && !v.enc {
			w, again := decodeVoice(encodeVoice(v))
			if !again || w.num != v.num || w.unit != v.unit || w.guid != v.guid || len(w.on) != len(v.on) || string(w.audio) != string(v.audio) {
				t.Errorf("%+v became %+v", v, w)
			}
		}
		n := &Net{Clients: map[string]*Peer{}, rx: map[string]*rxTalk{}}
		n.voicePacket(b)
		n.voicePacket(b)
	})
}

// Any server can send these lines, and any player fills in the "Client" part.
func FuzzServerMessage(f *testing.F) {
	for _, s := range []string{`{"MsgType":2,"Clients":[{"ClientGuid":"a","Name":"Bob","Coalition":2,"RadioInfo":{"radios":[{"freq":2.51e8,"modulation":0}],"unitId":3,"iff":{"mode3":1200}},"LatLngPosition":{"lat":41.6,"lng":41.5,"alt":10}}]}`,
		`{"MsgType":3,"Client":{"ClientGuid":"b","RadioInfo":{"unit":"` + GroupTag + `|1|xx"}}}`, `{"MsgType":0,"Client":{"ClientGuid":"b"}}`, `{"MsgType":5,"Client":{}}`, `{"MsgType":4}`, `null`} {
		f.Add(s)
	}
	g, err := NewGroup("abcde-fghij")
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, s string) {
		n := &Net{Clients: map[string]*Peer{}, seen: map[string]time.Time{}, Kick: make(chan struct{}, 1)}
		n.link = &srsConn{net: n, guid: "me", out: make(chan []byte, 8)}
		n.link.receive([]byte(s))
		n.link.receive([]byte(s))
		n.Peers()
		n.Mates(time.Now())
		units, _ := n.GroupUnits()
		for id, u := range units {
			g.Open(id, u)
		}
	})
}
