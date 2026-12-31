package app

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"ogma/internal/adapter/desktop"
	"ogma/internal/adapter/online"
	"ogma/internal/adapter/store"
	"ogma/internal/app/core"
	"ogma/internal/app/logs"
	"ogma/internal/domain/analysis"
	"ogma/internal/testkit"
)

// running is a whole Ogma, started as on a PC, without a window.
type running struct {
	*App
	addr string
	web  *http.Client
	key  atomic.Bool // the key to talk with is held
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
	r.joysticks, r.Voices.Open, r.Voices.Pressed = func() {}, noMic, func(desktop.PTT) bool { return r.key.Load() } // never those of this PC
	r.start(l)
	t.Cleanup(r.close)
	if r.export == nil {
		taken(t, "port 47811 is taken: close Ogma")
	}
	soon(t, "Ogma looks for a microphone", func() bool { return core.Locked(r.State, func() bool { return r.MicErr != "" }) })
	return r
}

// taken skips a test that has no port, except in CI, where nothing else uses it.
func taken(t *testing.T, why string) {
	if os.Getenv("CI") != "" {
		t.Fatal(why)
	}
	t.Skip(why)
}

func noMic(string) (core.Microphone, error) { return nil, errors.New("no microphone here") }

// atBatumi tells Ogma, as DCS does, that the player is parked at Batumi.
func (r *running) atBatumi(t *testing.T) {
	udp, err := net.Dial("udp4", "127.0.0.1:47811")
	if err != nil {
		t.Fatal(err)
	}
	defer udp.Close()
	fmt.Fprint(udp, `{"k":"o","id":"7","pilot":"Zorglub","type":"F-16C_50","lat":41.61,"lon":41.6,"alt":12,"agl":0,"own":true}`)
	soon(t, "the aircraft is known", func() bool { return core.Locked(r.State, func() bool { return r.E.Tr.Own != nil }) })
}

// kept checks that the flight and its recording both have this message and its answer.
func (r *running) kept(t *testing.T, said, answer string) {
	t.Helper()
	ids := store.FlightIDs(r.Dir, "")
	if len(ids) != 1 {
		t.Fatalf("%d flights kept", len(ids))
	}
	var f analysis.Flight
	b, err := os.ReadFile(store.FlightPath(r.Dir, ids[0], ".json"))
	if err != nil || json.Unmarshal(b, &f) != nil {
		t.Fatalf("flight: %v, %.200s", err, b)
	}
	if !slices.ContainsFunc(f.Lines, func(x analysis.FlightLine) bool { return x.Who == "moi" && x.Text == said }) ||
		!slices.ContainsFunc(f.Lines, func(x analysis.FlightLine) bool { return x.Who == "atc" && strings.Contains(x.Text, answer) }) {
		t.Errorf("the flight lacks the exchange: %+v", f.Lines)
	}
	l, err := logs.ReadRec(logs.RecPath(r.Dir, ids[0]))
	if err != nil {
		t.Fatal("recording: ", err)
	}
	if !slices.ContainsFunc(l, func(x logs.RecEvent) bool { return x.K == "m" && x.Text == said }) ||
		!slices.ContainsFunc(l, func(x logs.RecEvent) bool { return x.K == "r" && strings.Contains(x.Text, answer) }) {
		t.Errorf("the recording lacks the exchange: %+v", l)
	}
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
	r.atBatumi(t)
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
	r.kept(t, "Batumi Ground, Colt 1-1, radio check", "five by five")
	if _, err := net.DialTimeout("tcp4", r.addr, time.Second); err == nil {
		t.Error("the window server still listens")
	}
	if l, err := net.ListenPacket("udp4", "127.0.0.1:47811"); err != nil {
		t.Error("the port of DCS is not given back:", err)
	} else {
		l.Close()
	}
	r.web.CloseIdleConnections()
	const kept = 6 // what the test itself opened
	for end := time.Now().Add(5 * time.Second); runtime.NumGoroutine() > before+kept; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			b := make([]byte, 1<<20)
			t.Fatalf("%d goroutines before, %d after:\n%s", before, runtime.NumGoroutine(), b[:runtime.Stack(b, true)])
		}
	}
}

// The pilot still holds the key when Ogma closes, or has just released it: the message is
// understood, answered and saved all the same.
func TestCloseHearing(t *testing.T) {
	const said = "Batumi Ground, Colt 1-1, radio check"
	for name, released := range map[string]time.Duration{"held": -1, "just released": 0, "being understood": 200 * time.Millisecond} {
		t.Run(name, func(t *testing.T) {
			r := runApp(t, nil)
			r.atBatumi(t)
			r.Under(func() {
				r.Mic, r.Rec = &openMic{seconds: 2}, slowEar{during: func() { time.Sleep(250 * time.Millisecond) }, text: said}
			})
			r.key.Store(true)
			soon(t, "the message is recorded", func() bool { return core.Locked(r.State, func() bool { return r.Talking }) })
			if released >= 0 {
				r.key.Store(false)
				time.Sleep(released)
			}
			r.close()
			r.kept(t, said, "five by five")
		})
	}
}

// lateMic does something when it is closed, the last step before Ogma ends.
type lateMic struct {
	openMic
	closing func()
}

func (m *lateMic) Close() { m.closing() }

// After an update, the new version starts as soon as the port of the window is free: it must
// not be before the flight is saved and the microphone closed.
func TestCloseHolds(t *testing.T) {
	r, seen := runApp(t, nil), 0
	free := func() bool {
		l, err := net.Listen("tcp4", r.addr)
		if err == nil {
			l.Close()
		}
		return err == nil
	}
	look := func() {
		if seen++; free() {
			t.Error("another Ogma may start already")
		}
	}
	r.Under(func() { r.Mic = &lateMic{closing: look} })
	r.Life.Go(func() {
		<-r.Life.Done()
		time.Sleep(200 * time.Millisecond)
		look()
	})
	if r.close(); seen != 2 {
		t.Errorf("checked %d times", seen)
	}
	if !free() {
		t.Error("the port of the window is not given back")
	}
}

// The microphone may take a while to open: if Ogma has closed meanwhile, it does not stay on.
func TestMicClosing(t *testing.T) {
	a, m := newApp(t.TempDir()), &openMic{}
	a.Voices.Open = func(string) (core.Microphone, error) {
		a.Life.Stop()
		return m, nil
	}
	a.Voices.OpenMic()
	if !m.closed || a.Mic != nil {
		t.Error("the microphone stays open after Ogma closes")
	}
}

// The player changes microphone while the first one is still opening: the last choice wins,
// whether the first one works or not.
func TestMicLatest(t *testing.T) {
	for _, fails := range []error{nil, errors.New("too late")} {
		a, slow, fast := newApp(t.TempDir()), &openMic{}, &openMic{}
		choose := func(name string) { a.Under(func() { a.Cfg.Mic = name }) }
		a.Voices.Open = func(name string) (core.Microphone, error) {
			if name == "fast" {
				return fast, nil
			}
			choose("fast")
			a.Voices.OpenMic()
			if fails != nil {
				return nil, fails
			}
			return slow, nil
		}
		choose("slow")
		a.Voices.OpenMic()
		if a.Mic != core.Microphone(fast) || fast.closed || a.MicErr != "" || fails == nil && !slow.closed {
			t.Errorf("%v: the first choice replaces the last one (%q)", fails, a.MicErr)
		}
	}
}

// Choosing the key to talk with, and closing Ogma meanwhile: the settings do not change.
func TestCaptureKey(t *testing.T) {
	a, closing := newApp(t.TempDir()), false
	defer a.Life.Stop()
	old := a.Cfg.PTT
	a.Voices.Pressed = func(desktop.PTT) bool { return false }
	a.Voices.Scan = func(kind string, on func() bool) (desktop.PTT, bool) {
		if closing {
			a.Life.Stop()
		}
		return desktop.PTT{Key: 65}, on() != closing
	}
	pick := func() desktop.PTT {
		a.Under(func() { a.Cfg.PTT = old })
		if err := a.command([]byte(`{"cmd":"capture","arg":"key"}`)); err != nil {
			t.Fatal(err)
		}
		soon(t, "the key is chosen", func() bool { return core.Locked(a.State, func() bool { return a.Voices.Capture == "" }) })
		return core.Locked(a.State, func() desktop.PTT { return a.Cfg.PTT })
	}
	if p := pick(); p.Key != 65 {
		t.Errorf("key not kept: %+v", p)
	}
	closing = true
	if p := pick(); p != old {
		t.Errorf("settings changed while closing: %+v", p)
	}
}

// Two requests to quit at the same time remove the icon once, and an icon that does not
// answer does not keep Ogma open.
func TestLeave(t *testing.T) {
	a := newApp(t.TempDir())
	var n atomic.Int32
	stuck := make(chan bool)
	defer close(stuck)
	bye := func() { n.Add(1); <-stuck }
	set := make(chan bool)
	go func() { a.farewell.Store(&bye); close(set) }() // the icon appears a moment after the rest
	<-set
	var all sync.WaitGroup
	for range 3 {
		all.Go(a.leave)
	}
	from := time.Now()
	all.Wait()
	if d := time.Since(from); n.Load() != 1 || !a.Life.Over() || d > 3*time.Second {
		t.Errorf("icon removed %d times, closed: %t, in %s", n.Load(), a.Life.Over(), d)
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

// Ogma closes while the page of the phone opens: its port is given back all the same.
func TestPhoneClosing(t *testing.T) {
	try := func() error {
		l, err := net.Listen("tcp4", ":47813")
		if err == nil {
			l.Close()
		}
		return err
	}
	if err := try(); err != nil {
		taken(t, "port 47813 is taken")
	}
	for i := range 300 { // the two only meet from time to time
		a := emptyApp()
		a.Cfg.Phone, a.Cfg.PhoneKey = true, "abcdefghjkmn"
		ready := make(chan bool)
		go func() {
			ready <- true
			for from := time.Now(); time.Since(from) < time.Duration(i%100)*time.Microsecond; { // too short to sleep
			}
			a.Life.Stop()
		}()
		<-ready
		a.Under(a.Phone.SetPhone)
		a.Under(a.Phone.Close)
		a.Life.End(time.Second)
		if err := try(); err != nil {
			t.Fatalf("attempt %d: %v", i, err)
		}
	}
}

// The page of the phone opens with its secret address only, and disabling it cuts the
// phones already connected.
func TestPhoneServer(t *testing.T) {
	r := runApp(t, func(c *core.Config) { c.Phone, c.PhoneKey = true, "abcdefghjkmn" })
	if s := core.Locked(r.State, r.Phone.PhoneView); s["err"] == "port 47813 déjà utilisé" {
		taken(t, "port 47813 is taken")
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
