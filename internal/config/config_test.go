package config

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"ogma/assets"
)

type sample struct {
	SafeRadius float64 `unit:"m"`
	Under      int     `unit:"ft"`
	Every      time.Duration
	Share      float64
	Hold       float64 `unit:"s"`
}

const good = "; a comment\n[area]\nsafe_radius = 1.6 nm  # around\nunder = 500 ft\n\nevery = 1.5 min\nshare = 0.25\nhold = 1500 ms\n"

func TestRead(t *testing.T) {
	var s sample
	if err := read(strings.ReplaceAll(good, "\n", "\r\n"), map[string]any{"area": &s}); err != nil {
		t.Fatal(err)
	}
	if want := (sample{1.6 * 1852, 500, 90 * time.Second, 0.25, 1.5}); s != want {
		t.Errorf("read %+v, want %+v", s, want)
	}
}

// Ogma must not start with a value it did not understand.
func TestReadRefuses(t *testing.T) {
	for _, c := range []struct{ old, new, want string }{
		{"share = 0.25\nhold = 1500 ms\n", "", "[area] share: missing"},
		{"share", "shares", "[area] shares: unknown"},
		{"share = 0.25", "share = 0.25\nshare = 0.3", "share is given twice"},
		{"[area]", "[areas]", "[area] section: missing"},
		{"[area]", "[area]\n[area]", "unknown or given twice"},
		{"[area]\n", "", "expected name = value"},
		{"500 ft", "500", "should be a number and its unit"},
		{"500 ft", "500 m", `"m" is not a unit of ft`},
		{"500 ft", "500.5 ft", "should be a whole number"},
		{"1.6 nm", "1.6 miles", `"miles" is not a unit of m`},
		{"1.5 min", "1.5 nm", `"nm" is not a unit of time`},
		{"0.25", "0.25 s", "should be a number"},
		{"0.25", "a lot", "should be a number"},
		{"0.25", "x", "is not a number"},
	} {
		text := strings.Replace(good, c.old, c.new, 1)
		if err := read(text, map[string]any{"area": new(sample)}); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q instead of %q: %v, want %s", c.new, c.old, err, c.want)
		}
	}
}

// The scripts installed in DCS and the messages of the window repeat the ports: they cannot
// read the file.
func TestPorts(t *testing.T) {
	for _, c := range []struct {
		name, text, re string
		port           int
	}{
		{"OgmaExport.lua", string(assets.ExportLua), `127\.0\.0\.1", (\d+)`, Ports.FromDcs},
		{"OgmaHook.lua", string(assets.HookLua), `setsockname\("127\.0\.0\.1", (\d+)`, Ports.ToDcs},
		{"OgmaHook.lua", string(assets.HookLua), `sendto\(s, "127\.0\.0\.1", (\d+)`, Ports.FromDcs},
	} {
		if m := regexp.MustCompile(c.re).FindStringSubmatch(c.text); m == nil || m[1] != strings.TrimPrefix(Local(c.port), "127.0.0.1:") {
			t.Errorf("%s: %v, want port %d", c.name, m, c.port)
		}
	}
}
