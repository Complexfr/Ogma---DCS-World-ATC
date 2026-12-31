package app

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"ogma/internal/adapter/desktop"
	"ogma/internal/adapter/online"
	"ogma/internal/adapter/store"
	"ogma/internal/app/core"
	"ogma/internal/testkit"
)

// running is a whole Ogma, started as on a PC, without a window.
type running struct {
	*App
	addr string
	web  *http.Client
}

// runApp starts Ogma with these settings and closes it at the end of the test.
func runApp(t *testing.T, change func(*core.Config)) *running {
	repo := online.UpdateRepo
	online.UpdateRepo = "" // nothing goes out to the Internet
	t.Cleanup(func() { online.UpdateRepo = repo })
	dir := t.TempDir()
	c := core.Defaults()
	c.Source, c.PTT, c.Updates, c.Common = "dcs", desktop.PTT{}, false, false
	if change != nil {
		change(&c)
	}
	b, _ := json.Marshal(c)
	if err := os.WriteFile(filepath.Join(dir, "config.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	r := &running{App: newApp(dir), addr: l.Addr().String(), web: &http.Client{Transport: &http.Transport{}, Timeout: 5 * time.Second}}
	r.start(l)
	t.Cleanup(r.close)
	if r.export == nil {
		t.Skip("port 47811 is taken: close Ogma")
	}
	return r
}

// ask sends a request as the window does.
func (r *running) ask(t *testing.T, method, path, host, body string) (int, string) {
	q, _ := http.NewRequest(method, "http://"+r.addr+path, strings.NewReader(body))
	q.Host = host
	q.Header.Set("Content-Type", "application/json")
	x, err := r.web.Do(q)
	if err != nil {
		t.Fatal(method, path, err)
	}
	defer x.Body.Close()
	b, _ := io.ReadAll(x.Body)
	return x.StatusCode, string(b)
}

// soon waits for something done in the background.
func soon(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); !ok(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("never happens: ", what)
		}
	}
}

// Ogma starts, hears DCS, answers its window, then closes: the flight is saved, the
// ports are given back and nothing keeps running.
func TestStartAndClose(t *testing.T) {
	before := runtime.NumGoroutine()
	r := runApp(t, nil)

	udp, err := net.Dial("udp4", "127.0.0.1:47811")
	if err != nil {
		t.Fatal(err)
	}
	defer udp.Close()
	fmt.Fprint(udp, `{"k":"o","id":"7","pilot":"Zorglub","type":"F-16C_50","lat":41.61,"lon":41.6,"alt":12,"agl":0,"own":true}`)
	soon(t, "the aircraft is known", func() bool { return core.Locked(r.State, func() bool { return r.Own() != nil }) })
	if n, s := r.ask(t, "POST", "/api/cmd", core.UiAddr, `{"cmd":"say","arg":"Batumi Ground, Colt 1-1, radio check"}`); n >= 300 {
		t.Fatal(n, s)
	}
	soon(t, "ATC answers", func() bool {
		_, s := r.ask(t, "GET", "/api/state?since=0", core.UiAddr, "")
		return strings.Contains(s, "five by five")
	})

	from := time.Now()
	r.close()
	if d := time.Since(from); d > 5*time.Second {
		t.Error("closing takes", d)
	}
	r.close() // twice does no harm
	if l, _ := os.ReadDir(store.FlightDir(r.Dir)); len(l) == 0 {
		t.Error("the flight is lost")
	}
	if _, err := net.DialTimeout("tcp4", r.addr, time.Second); err == nil {
		t.Error("the window server still listens")
	}
	if l, err := net.ListenPacket("udp4", "127.0.0.1:47811"); err != nil {
		t.Error("the port of DCS is not given back:", err)
	} else {
		l.Close()
	}
	r.web.CloseIdleConnections()
	const kept = 6 // joysticks and what the test itself opened
	for end := time.Now().Add(5 * time.Second); runtime.NumGoroutine() > before+kept; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			b := make([]byte, 1<<20)
			t.Fatalf("%d goroutines before, %d after:\n%s", before, runtime.NumGoroutine(), b[:runtime.Stack(b, true)])
		}
	}
}

// Ogma leaves the SRS server when it closes, so that the others do not keep hearing of it.
func TestCloseShared(t *testing.T) {
	srs := testkit.NewFakeSRS(t)
	r := runApp(t, func(c *core.Config) { c.Shared, c.SrsManual, c.SrsAddr = true, true, srs.Addr })
	soon(t, "Ogma is on the SRS server", func() bool { return srs.Present() > 0 })
	r.close()
	soon(t, "Ogma leaves the SRS server", func() bool { return srs.Present() == 0 })
	r.Under(r.Sharing.SetShared)
	if core.Locked(r.State, func() bool { return r.Sharing.Sh != nil }) {
		t.Error("Ogma connects again while closing")
	}
}

// Only the page of Ogma may talk to it, whatever another program of the PC sends.
func TestWindowServer(t *testing.T) {
	r := runApp(t, nil)
	slow, err := net.Dial("tcp4", r.addr)
	if err != nil {
		t.Fatal(err)
	}
	defer slow.Close()
	io.WriteString(slow, "GET / HTTP/1.1\r\nHost: ")
	for _, x := range []struct {
		method, path, host, body string
		want                     int
	}{
		{"GET", "/", core.UiAddr, "", 200},
		{"GET", "/api/state", core.UiAddr, "", 200},
		{"GET", "/api/state", "evil.example:47810", "", 403},
		{"POST", "/api/cmd", "evil.example", `{"cmd":"say","arg":"x"}`, 403},
		{"DELETE", "/api/cmd", core.UiAddr, "", 405},
		{"GET", "/api/vols/../../config.json", core.UiAddr, "", 404},
		{"GET", "/nothing", core.UiAddr, "", 404},
	} {
		if n, s := r.ask(t, x.method, x.path, x.host, x.body); n != x.want {
			t.Errorf("%s %s from %s: %d instead of %d: %.100s", x.method, x.path, x.host, n, x.want, s)
		}
	}
	for _, x := range []string{"", "{", "[]", `{"cmd":3}`} {
		if _, s := r.ask(t, "POST", "/api/cmd", core.UiAddr, x); !strings.Contains(s, `"error"`) {
			t.Errorf("command %q accepted: %s", x, s)
		}
	}
	// Another site opened in the browser cannot either.
	q, _ := http.NewRequest("GET", "http://"+r.addr+"/api/state", nil)
	q.Host = core.UiAddr
	q.Header.Set("Origin", "http://evil.example")
	if x, err := r.web.Do(q); err != nil || x.StatusCode != 403 {
		t.Error("another site can read the state:", x, err)
	}
	// Who connects without finishing the request does not keep the connection for ever.
	slow.SetReadDeadline(time.Now().Add(15 * time.Second))
	if _, err := io.Copy(io.Discard, slow); err != nil {
		t.Error("a stuck connection is kept:", err)
	}
}

// The page of the phone opens with its secret address only, and disabling it cuts the
// phones already connected.
func TestPhoneServer(t *testing.T) {
	r := runApp(t, func(c *core.Config) { c.Phone, c.PhoneKey = true, "abcdefghjkmn" })
	if s := core.Locked(r.State, r.Phone.PhoneView); s["err"] == "port 47813 déjà utilisé" {
		t.Skip("port 47813 is taken")
	}
	ask := func(method, path, body string) (int, string) {
		q, _ := http.NewRequest(method, "http://127.0.0.1:47813"+path, strings.NewReader(body))
		q.Header.Set("Content-Type", "application/json")
		x, err := r.web.Do(q)
		if err != nil {
			t.Fatal(method, path, err)
		}
		defer x.Body.Close()
		b, _ := io.ReadAll(x.Body)
		return x.StatusCode, string(b)
	}
	for _, x := range []struct {
		method, path, body string
		want               int
	}{
		{"GET", "/abcdefghjkmn/", "", 200},
		{"GET", "/abcdefghjkmn", "", 200}, // sent to the address with a slash
		{"GET", "/abcdefghjkmn/state", "", 200},
		{"GET", "/", "", 404},
		{"GET", "/abcdefghjkmx/state", "", 404},
		{"GET", "/abcdefghjkmn/api/state", "", 404},
		{"POST", "/abcdefghjkmn/cmd", `{"cmd":"say","arg":"Batumi Ground, Colt 1-1, radio check"}`, 204},
		{"POST", "/abcdefghjkmn/cmd", `{"cmd":"config","arg":""}`, 400}, // the settings stay on the PC
		{"POST", "/abcdefghjkmn/cmd", `{"cmd":"say","arg":"` + strings.Repeat("x", 400) + `"}`, 400},
	} {
		if n, s := ask(x.method, x.path, x.body); n != x.want {
			t.Errorf("%s %s: %d instead of %d: %.100s", x.method, x.path, n, x.want, s)
		}
	}
	if _, s := ask("GET", "/abcdefghjkmn/state", ""); strings.Contains(s, "abcdefghjkmn") || strings.Contains(s, `"config"`) {
		t.Error("the phone receives the settings")
	}

	phone, err := net.Dial("tcp4", "127.0.0.1:47813")
	if err != nil {
		t.Fatal(err)
	}
	defer phone.Close()
	in := bufio.NewReader(phone)
	fmt.Fprint(phone, "GET /abcdefghjkmn/logo.svg HTTP/1.1\r\nHost: x\r\n\r\n")
	x, err := http.ReadResponse(in, nil)
	if err != nil || x.StatusCode != 200 {
		t.Fatal(x, err)
	}
	io.Copy(io.Discard, x.Body)
	r.Under(func() { r.Cfg.Phone = false; r.Phone.SetPhone() })
	phone.SetDeadline(time.Now().Add(3 * time.Second))
	fmt.Fprint(phone, "GET /abcdefghjkmn/state HTTP/1.1\r\nHost: x\r\n\r\n")
	if x, err := http.ReadResponse(in, nil); err == nil {
		t.Error("a phone already connected is still served:", x.Status)
	}
}
