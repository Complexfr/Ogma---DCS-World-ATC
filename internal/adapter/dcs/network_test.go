package dcs

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"ogma/internal/domain/traffic"
)

// tacviewServer accepts one player and lets talk decide what they receive.
func tacviewServer(t *testing.T, talk func(net.Conn)) string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			talk(c)
			c.Close()
		}
	}()
	return l.Addr().String()
}

func TestTacviewBadServer(t *testing.T) {
	const hello = "XtraLib.Stream.0\nTacview.RealTimeTelemetry.0\nHost\n\x00"
	for _, x := range []struct {
		name, want string
		talk       func(net.Conn)
	}{
		{"cut at once", "pas un serveur Tacview", func(net.Conn) {}},
		{"another program", "pas un serveur Tacview", func(c net.Conn) { io.WriteString(c, "HTTP/1.1 400 Bad Request\r\n\r\n\x00") }},
		{"password refused", "vérifie le mot de passe", func(c net.Conn) { io.WriteString(c, hello); io.ReadFull(c, make([]byte, 10)) }},
		{"cut during the flight", "flux interrompu", func(c net.Conn) {
			io.WriteString(c, hello+"FileType=text/acmi/tacview\n#0\n1,T=1|2|3,Type=Air+FixedWi")
			io.ReadFull(c, make([]byte, 10))
		}},
	} {
		t.Run(x.name, func(t *testing.T) {
			at, said, stop := tacviewServer(t, x.talk), make(chan string, 20), make(chan struct{})
			over := make(chan struct{})
			go func() {
				defer close(over)
				RunTacview(at, "", stop, func([]traffic.Obs, []traffic.Obs, string) {}, func(s string) { said <- s })
			}()
			for end := time.After(5 * time.Second); ; {
				select {
				case s := <-said:
					if !strings.HasPrefix(s, "déconnecté") {
						continue
					}
					if !strings.Contains(s, x.want) {
						t.Errorf("%q instead of %q", s, x.want)
					}
				case <-end:
					t.Error("the player is not told")
				}
				break
			}
			close(stop)
			select {
			case <-over:
			case <-time.After(2 * time.Second):
				t.Error("does not stop")
			}
		})
	}
}

// Stopping cuts a server that says nothing, without waiting for it.
func TestTacviewStop(t *testing.T) {
	in := make(chan struct{})
	at := tacviewServer(t, func(c net.Conn) { close(in); io.Copy(io.Discard, c) })
	stop, over := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(over)
		RunTacview(at, "", stop, func([]traffic.Obs, []traffic.Obs, string) {}, func(string) {})
	}()
	<-in
	close(stop)
	select {
	case <-over:
	case <-time.After(2 * time.Second):
		t.Error("still waiting for the server")
	}
}

// The port of DCS receives anything a program of this PC sends to it.
func TestExportPort(t *testing.T) {
	got := make(chan ExportMsg, 10)
	l, err := ListenExport(func(m ExportMsg) { got <- m })
	if err != nil {
		t.Skip("port 47811 is taken:", err)
	}
	c, err := net.Dial("udp4", "127.0.0.1:47811")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	for _, x := range []string{"", "\x00\x01", "{", `[]`, `{"k":3}`, `{"k":"o","lat":"x"}`, strings.Repeat("x", 60000)} {
		c.Write([]byte(x))
	}
	fmt.Fprint(c, `{"k":"h","ok":true}`)
	select {
	case m := <-got:
		if m.K != "h" || m.OK == nil || !*m.OK {
			t.Errorf("%+v", m)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("deaf after bad messages")
	}
	l.Close()
	l, err = ListenExport(func(ExportMsg) {})
	if err != nil {
		t.Fatal("port not given back:", err)
	}
	l.Close()
}

func FuzzAcmi(f *testing.F) {
	for _, s := range []string{"0,ReferenceLongitude=40", "0,ReferenceLatitude=41\n#0.1\n102,T=1.5|0.6|500|||,Type=Air+FixedWing,Name=F-16C_50,Pilot=Bob\\, Jr\n#2", "-102", "102,T=", "0,ReferenceLatitude=Inf\n1,T=NaN|1|2,AGL=-Inf,Heading=nan,Type=Air\n1,T=1|1|2", "0,Event=Message|102|x", "#x\n,=|"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		var a Acmi
		for l := range strings.Lines(s) {
			a.Line(strings.TrimRight(l, "\r\n"))
		}
		l, ships := a.Objects()
		if _, err := json.Marshal(append(l, ships...)); err != nil {
			t.Error("the window cannot read it:", err)
		}
	})
}

func FuzzExport(f *testing.F) {
	for _, s := range []string{`{"k":"w","ok":true,"l":[["1","F-16C_50","Bob",41.6,41.5,500,"b",1,90],[],[null,1,{}]]}`, `{"k":"o","id":"3","r":[[1,2.51e8,1],[1]]}`} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		var m ExportMsg
		if json.Unmarshal(b, &m) == nil {
			l, ships := m.Objects()
			if len(l)+len(ships) > len(m.L) {
				t.Errorf("%d objects from %d", len(l)+len(ships), len(m.L))
			}
		}
	})
}
