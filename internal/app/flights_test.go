package app

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"strings"
	"sync"
	"testing"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/app/core"
)

// Damaged messages from DCS, SRS and the window must not break anything.
func TestGarbageInput(t *testing.T) {
	// TestOverlayLua runs at the same time in another process, and listens on the real port.
	send := dcs.ToOverlay
	dcs.ToOverlay = func(string) {}
	defer func() { dcs.ToOverlay = send }()
	a := newApp(t.TempDir())
	a.Cfg.Source = "dcs"
	r := rand.New(rand.NewSource(1))
	kinds := []string{"o", "w", "s", "m", "h", "c", "", "zz"}
	num := func() any {
		return []any{0, -1, 1e300, -1e300, 90, 180, 41.6, 1e-320, nil, "x", true, []int{1}, 45.0 + r.Float64()}[r.Intn(13)]
	}
	try := func(what string, f func()) {
		defer func() {
			if x := recover(); x != nil {
				t.Fatalf("%s : %v", what, x)
			}
		}()
		f()
	}
	for i := 0; i < 20000; i++ {
		v := map[string]any{"k": kinds[r.Intn(len(kinds))]}
		for _, k := range []string{"id", "type", "pilot", "text", "lat", "lon", "alt", "agl", "gear", "mmhg", "wn", "we", "side", "tod", "own", "ok", "l", "r", "v", "rn", "dyn", "t", "dens", "vis", "base", "preset", "prec", "fog", "fogtop", "dust"} {
			switch r.Intn(5) {
			case 0:
				v[k] = num()
			case 1, 2:
				v[k] = map[string]any{"id": "1", "type": "FA-18C_hornet", "pilot": "é\x00", "text": "request taxi", "lat": 41.6, "lon": 41.6, "alt": 500, "agl": 100, "l": []any{[]any{num(), num(), num(), num(), num(), num(), num(), num()}, []any{}, nil}, "r": []any{[]any{num(), num()}, []any{}, []any{38, 131e6, 1}}, "preset": "Preset99999999999999999999", "own": true, "ok": true}[k]
			}
		}
		b, _ := json.Marshal(v)
		var m dcs.ExportMsg
		if json.Unmarshal(b, &m) != nil {
			continue
		}
		try(string(b), func() {
			a.Link.OnExport(m)
			if i%50 == 0 {
				a.Mu.Lock()
				a.E.Tick()
				a.E.CurrentAtis()
				a.Mu.Unlock()
				if _, err := json.Marshal(a.state(0)); err != nil {
					t.Fatalf("state unreadable by the window after %s: %v", b, err)
				}
			}
		})
	}
	args := []string{"", "x", "parking", "boat", "far", "none", "enemy", "-1", "999999999999", "{}", strings.Repeat("a", 5000), "é\xff", "0", "ifr", "vfr"}
	for i := 0; i < 1500; i++ {
		cmd := []string{"say", "config", "reset", "place", "scenario", "unbind", "calibrer", "calibrer-zero", "sous-titre", "atis", "exercice", "kneeboard", "vols-zero", "rien", "install", "uninstall"}[r.Intn(16)]
		c := map[string]any{"Cmd": cmd, "Arg": args[r.Intn(len(args))]}
		if cmd == "config" {
			o := map[string]any{}
			d, _ := json.Marshal(core.Defaults())
			json.Unmarshal(d, &o)
			for k := range o {
				if k == "Shared" || k == "shared" || strings.HasPrefix(strings.ToLower(k), "mic") {
					continue
				}
				if r.Intn(6) == 0 {
					o[k] = []any{num(), "x", "", -5, 1e9, true, "Caucase|Batumi", "Nulle|Part"}[r.Intn(8)]
				}
			}
			c["Config"] = o
		}
		b, _ := json.Marshal(c)
		try(string(b), func() {
			a.command(b)
			if _, err := json.Marshal(a.state(0)); err != nil {
				t.Fatalf("state unreadable after %s: %v", b, err)
			}
			a.setup()
		})
	}
	for _, s := range []string{"", "null", "[]", "{", `{"Cmd":1}`, `{"Cmd":"config"}`, `{"Cmd":"config","Config":null}`, `{"Cmd":"config","Config":[]}`} {
		try(s, func() { a.command([]byte(s)) })
	}
}

// DCS positions, window and radio at the same time: no data may be read while
// another goroutine changes it (run with -race).
func TestAllAtOnce(t *testing.T) {
	a := newApp(t.TempDir())
	a.Cfg.Source = "dcs"
	stop := time.Now().Add(3 * time.Second)
	var wg sync.WaitGroup
	work := func(f func(i int)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; time.Now().Before(stop); i++ {
				f(i)
				time.Sleep(time.Millisecond)
			}
		}()
	}
	work(func(i int) {
		b := fmt.Sprintf(`{"k":"s","id":"1","type":"FA-18C_hornet","pilot":"x","lat":%f,"lon":41.6,"alt":500,"agl":%d,"own":true,"ok":true}`, 41.6+float64(i%300)/1e4, i%900)
		var m dcs.ExportMsg
		if json.Unmarshal([]byte(b), &m) == nil {
			a.Link.OnExport(m)
		}
	})
	work(func(i int) {
		b := fmt.Sprintf(`{"k":"w","o":[{"id":"%d","type":"F-16C_50","pilot":"y","lat":41.6,"lon":%f,"alt":900,"agl":800}]}`, i%9, 41.5+float64(i%300)/1e4)
		var m dcs.ExportMsg
		if json.Unmarshal([]byte(b), &m) == nil {
			a.Link.OnExport(m)
		}
	})
	said := []string{"request taxi", "ready for departure", "inbound for landing", "wind", "say again", "demande roulage"}
	for range 2 {
		work(func(i int) {
			b, _ := json.Marshal(map[string]any{"Cmd": "say", "Arg": "Batumi Tower, Colt 1-1, " + said[i%len(said)]})
			a.command(b)
		})
		work(func(i int) { a.state(0) })
	}
	work(func(i int) {
		c := core.Defaults()
		c.Press, c.Moods = []string{"", "inhg", "hpa"}[i%3], i%3 == 0
		b, _ := json.Marshal(map[string]any{"Cmd": "config", "Config": c})
		if i%20 == 0 {
			a.command(b)
		}
	})
	work(func(i int) {
		a.Mu.Lock()
		a.E.Tick()
		a.Mu.Unlock()
	})
	wg.Wait()
}
