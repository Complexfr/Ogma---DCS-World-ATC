package app

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/adapter/desktop"
	"ogma/internal/app/core"
	"ogma/internal/app/voices"
	"ogma/internal/config"
	"ogma/internal/domain/geo"
)

// bridged is Ogma with the bridge on, and a Hornet whose second radio is on the frequency of Batumi Tower.
type bridged struct {
	*App
	window
	t *testing.T
}

func newBridged(t *testing.T) *bridged {
	a := newApp(t.TempDir())
	t.Cleanup(func() { a.Life.End(time.Second) }) // nothing of this test reads the settings of the next one
	a.Cfg.Bridge, a.Cfg.Source = true, "dcs"
	r := [][]float64{{38, 305e6, 1}, {39, 131e6, 1}}
	a.Link.OnExport(dcs.ExportMsg{K: "o", ID: "1", Type: "FA-18C_hornet", Lat: geo.Batumi.Lat, Lon: geo.Batumi.Lon, R: &r})
	return &bridged{a, window{a.routes()}, t}
}

func (b *bridged) do(order string) (map[string]any, string) {
	b.t.Helper()
	return b.post(b.t, "/api/bridge", `{"v":1,`+order+`}`)
}

func (b *bridged) call(id, text, local string, radio int) map[string]any {
	b.t.Helper()
	m, why := b.do(fmt.Sprintf(`"do":"call","id":%q,"text":%q,"local":%q,"radio":%d`, id, text, local, radio))
	if why != "" {
		b.t.Fatalf("%q: %s", text, why)
	}
	return m
}

// said counts the lines of the window by author.
func (b *bridged) said(who string) (n int) {
	b.Under(func() {
		for _, x := range b.Log {
			if x.Who == who {
				n++
			}
		}
	})
	return
}

func TestBridgeCall(t *testing.T) {
	for _, c := range []struct {
		name, text, local string
		radio             int
		taken, heard      bool
		by, why           string
	}{
		{name: "by name", text: "Batumi Tower, Colt 1-1, radio check", local: "none", radio: 2, taken: true, heard: true, by: "name"},
		{name: "by name, exact", text: "Batumi Tower, Colt 1-1, radio check", local: "exact", radio: 2, taken: true, heard: true, by: "name"},
		{name: "by frequency", text: "zorglub gloubi", local: "none", radio: 2, taken: true, heard: true, by: "frequency"},
		{name: "exact on the frequency", text: "two, engage bandits", local: "exact", radio: 2, by: "none"},
		{name: "for somebody else", text: "two, engage bandits", local: "none", radio: 1, by: "none"},
		{name: "wrong radio", text: "Batumi Tower, Colt 1-1, radio check", local: "none", radio: 1, taken: true, by: "name", why: "aucune station sur 305.000"},
		{name: "callsign on the wrong radio", text: "Colt 1-1, radio check", local: "none", radio: 1, by: "none"},
		{name: "radio unknown", text: "Colt 1-1, radio check", local: "none", taken: true, heard: true, by: "callsign"},
		{name: "mayday", text: "Mayday mayday mayday, Colt 1-1, engine fire, returning to land", local: "none", taken: true, heard: true, by: "emergency"},
		{name: "mayday, exact", text: "Mayday mayday mayday, Colt 1-1, engine fire, returning to land", local: "exact", radio: 2, taken: true, heard: true, by: "emergency"},
		{name: "mayday to somebody else", text: "Mayday mayday mayday, Colt 1-1, engine fire, returning to land", local: "none", radio: 1, by: "none"},
		{name: "nothing said", text: " ", local: "none", radio: 2, by: "none"},
	} {
		b := newBridged(t)
		m := b.call("a", c.text, c.local, c.radio)
		why, _ := m["why"].(string)
		if m["taken"] != c.taken || m["heard"] != c.heard || m["by"] != c.by || !strings.HasPrefix(why, c.why) || (why == "") != (c.why == "") {
			t.Errorf("%s: %v", c.name, m)
		}
		want := 0
		if c.taken {
			want = 1
		}
		if b.said("moi") != want || b.said("atc") > 0 != c.heard {
			t.Errorf("%s: %d messages of the pilot, %d of ATC", c.name, b.said("moi"), b.said("atc"))
		}
		if b.Talking || b.TxRadio != -1 {
			t.Errorf("%s: the radio is still held", c.name)
		}
	}
}

// The same message sent again is answered the same way, and heard once. Only the last ones are remembered.
func TestBridgeTwice(t *testing.T) {
	b := newBridged(t)
	first := b.call("a", "Batumi Tower, Colt 1-1, radio check", "none", 2)
	again := b.call("a", "something else", "none", 1)
	if fmt.Sprint(first) != fmt.Sprint(again) || b.said("moi") != 1 {
		t.Errorf("%v then %v, %d messages", first, again, b.said("moi"))
	}
	for i := range config.Bridge.Kept {
		b.call(fmt.Sprint(i), "two, engage bandits", "none", 1)
	}
	if b.call("a", "two, engage bandits", "none", 1)["taken"] != false {
		t.Error("an old message is still remembered")
	}
}

// The radio and its frequencies are those of the press, whatever changes before the message arrives.
func TestBridgePress(t *testing.T) {
	b := newBridged(t)
	if m, why := b.do(`"do":"press","id":"a","radio":2`); why != "" || m["radio"] != 2.0 || m["why"] != "" {
		t.Fatalf("%v, %s", m, why)
	}
	if !b.Talking || b.TxRadio != 2 {
		t.Error("ATC does not wait for the pilot")
	}
	r := [][]float64{{38, 305e6, 1}, {39, 305e6, 1}}
	b.Link.OnExport(dcs.ExportMsg{K: "o", ID: "1", Type: "FA-18C_hornet", Lat: geo.Batumi.Lat, Lon: geo.Batumi.Lon, R: &r})
	m, _ := b.do(`"do":"call","id":"a","text":"zorglub gloubi","local":"none","radio":1,"voice":{"atMs":200,"durS":2.5,"gap":0.1}`)
	if m["by"] != "frequency" || m["heard"] != true {
		t.Errorf("%v", m)
	}
	if b.Talking || b.TxRadio != -1 {
		t.Error("the radio is still held")
	}
	if m, _ = b.do(`"do":"press","id":"b","radio":1`); !strings.HasPrefix(m["why"].(string), "aucune station") || b.Talking {
		t.Errorf("a radio nobody listens to: %v, talking %t", m, b.Talking)
	}
	r[1][1] = 131e6
	b.Link.OnExport(dcs.ExportMsg{K: "o", ID: "1", Type: "FA-18C_hornet", Lat: geo.Batumi.Lat, Lon: geo.Batumi.Lon, R: &r})
	b.do(`"do":"press","id":"c","radio":2`)
	if b.do(`"do":"release","id":"b"`); !b.Talking {
		t.Error("an old press released the new one")
	}
	if b.do(`"do":"release","id":"c"`); b.Talking {
		t.Error("the radio is still held after the release")
	}
	b.do(`"do":"release","id":"d"`)
	for _, id := range []string{"a", "c", "d"} { // the requests may cross each other
		if b.do(`"do":"press","id":"` + id + `","radio":2`); b.Talking {
			t.Errorf("%s: a press that comes after its end holds the radio", id)
		}
	}
}

func TestBridgeRefuses(t *testing.T) {
	b := newBridged(t)
	for order, want := range map[string]string{
		`{"v":2,"do":"hello"}`:          "version",
		`{"do":"hello"}`:                "version",
		`{"v":1,"do":"dance","id":"a"}`: "request",
		`{"v":1,"do":"press"}`:          "request",
		`{"v":1,"do":"call","id":"a","text":"x","local":"maybe"}`:     "request",
		`{"v":1,"do":"press","id":"a","radio":-1}`:                    "request",
		`{"v":1,"do":"press","id":"` + strings.Repeat("a", 65) + `"}`: "request",
		`{"v":1,`:                          "request",
		`{"v":1,"do":"hello","later":[1]}`: "",
	} {
		if m, why := b.post(t, "/api/bridge", order); why != want || m["v"] != 1.0 {
			t.Errorf("%.60s: %v", order, m)
		}
	}
	if r := b.ask("POST", "/api/bridge", "text/plain", `{"v":1,"do":"hello"}`); r.Code != 415 {
		t.Errorf("text: %d", r.Code)
	}
	for name, h := range map[string][2]string{"another site": {core.UiAddr, "https://example.com"}, "another name": {"example.com", ""}} {
		q := httptest.NewRequest("POST", "/api/bridge", strings.NewReader(`{"v":1,"do":"hello"}`))
		q.Host = h[0]
		q.Header.Set("Content-Type", "application/json")
		if h[1] != "" {
			q.Header.Set("Origin", h[1])
		}
		r := httptest.NewRecorder()
		if b.h.ServeHTTP(r, q); r.Code != 403 {
			t.Errorf("%s: %d", name, r.Code)
		}
	}
	b.Cfg.Bridge = false
	if _, why := b.do(`"do":"hello"`); why != "off" || !b.Voices.Lent.IsZero() && b.Cfg.Bridge {
		t.Errorf("option off: %q", why)
	}
	b.Cfg.Bridge = true
	b.Life.Stop()
	if _, why := b.do(`"do":"hello"`); why != "closing" {
		t.Errorf("Ogma closing: %q", why)
	}
}

func TestBridgeHello(t *testing.T) {
	b := newBridged(t)
	b.Under(func() { b.E.Pilot("guest", "Viper 2-1").Names = []string{"Zorglub"} })
	var m struct {
		V       []int
		Ogma    string
		On      bool
		LeaseMs int
		Words   []string
	}
	if err := json.Unmarshal(b.ask("GET", "/api/bridge", "", "").Body.Bytes(), &m); err != nil || len(m.V) != 1 || m.V[0] != voices.BridgeVersion || m.Ogma == "" || !m.On || m.LeaseMs != 6000 {
		t.Errorf("%+v, %v", m, err)
	}
	if l := strings.Join(m.Words, "|"); !strings.Contains(l, "Batumi Tower|") || strings.Contains(l, " :") || strings.Contains(l, "Zorglub") || strings.Contains(l, "Viper") {
		t.Errorf("words %s", l)
	}
}

// The words hold the callsign of the settings, unless it is the name of somebody, and nothing if the option is
// off: the other program may send them to a service.
func TestBridgeWords(t *testing.T) {
	for _, c := range []struct {
		name string
		set  func(a *App)
		want string // first word
	}{
		{name: "callsign", set: func(a *App) {}, want: "Colt one one"},
		{name: "another name used on the radio", set: func(a *App) { a.Own().Callsign = "Zorglub" }, want: "Colt one one"},
		{name: "callsign in the name of the player", set: func(a *App) { a.Player = "Colt 1-1 | Zorglub" }, want: "Colt one one"},
		{name: "name of the player", set: func(a *App) { a.Player = "Colt 1-1" }, want: "Batumi Tower"},
		{name: "nickname", set: func(a *App) { a.Cfg.Callsign, a.Player = "Zorglub", "Viper 2-1 | Zorglub" }, want: "Batumi Tower"},
		{name: "nickname of the crew", set: func(a *App) { a.Cfg.Callsign, a.Own().Crew = "Zorglub", []string{"Zorglub"} }, want: "Batumi Tower"},
		{name: "option off", set: func(a *App) { a.Cfg.Bridge = false }},
	} {
		b := newBridged(t)
		b.Under(func() { c.set(b.App) })
		l, _ := b.Bridge.Hello()["words"].([]string)
		if got := strings.Join(l[:min(1, len(l))], ""); !strings.EqualFold(got, c.want) || strings.Contains(strings.Join(l, " "), "Zorglub") {
			t.Errorf("%s: %q", c.name, got)
		}
	}
}

// In Shared mode, ATC hears the pilot through SRS: Ogma only says that the message is not for the others.
func TestBridgeShared(t *testing.T) {
	b := newBridged(t)
	b.Mode = func() (shared, active, group bool) { return true, true, false }
	b.do(`"do":"press","id":"a","radio":2`)
	if b.Talking {
		t.Error("the key is counted twice")
	}
	m := b.call("a", "Batumi Tower, Colt 1-1, radio check", "none", 2)
	if m["taken"] != true || m["by"] != "srs" || b.said("moi") != 0 {
		t.Errorf("%v, %d messages", m, b.said("moi"))
	}
}

// While the other program lives, the keys of Ogma do not record the pilot a second time. Once it is
// silent, they work again, and a key it left down is released.
func TestBridgeLease(t *testing.T) {
	lease := config.Bridge.Lease
	config.Bridge.Lease = 60 * time.Millisecond
	t.Cleanup(func() { config.Bridge.Lease = lease })
	b := newBridged(t)
	b.do(`"do":"press","id":"a","radio":2`)
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if !core.Locked(b.State, func() bool { return b.Talking }) {
			break
		}
		if time.Now().After(end) {
			t.Fatal("the key stays down")
		}
	}
	if time.Now().Before(b.Voices.Lent) {
		t.Error("released too soon")
	}
	b.Life.End(time.Second)
}

func TestBridgeKeys(t *testing.T) {
	a, _, _, _ := inFlight(t)
	a.Cfg.Bridge, a.Voices.Lent = true, time.Now().Add(time.Hour)
	var up atomic.Bool
	a.Voices.Pressed = func(desktop.PTT) bool { return !up.Load() }
	a.Life.Go(a.Voices.PttLoop)
	time.Sleep(10 * config.Voice.KeyPoll)
	if core.Locked(a.State, func() bool { return a.Talking }) {
		t.Error("the pilot is recorded twice")
	}
	a.Under(func() { a.Voices.Lent = time.Now() })
	time.Sleep(10 * config.Voice.KeyPoll)
	if core.Locked(a.State, func() bool { return a.Talking }) {
		t.Error("the end of a message that the other program records is recorded too")
	}
	up.Store(true)
	time.Sleep(10 * config.Voice.KeyPoll)
	up.Store(false)
	soon(t, "the keys of Ogma work again", func() bool { return core.Locked(a.State, func() bool { return a.Talking }) })
}
