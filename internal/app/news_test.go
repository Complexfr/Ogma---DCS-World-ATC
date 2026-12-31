package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ogma/internal/adapter/desktop"
	"ogma/internal/adapter/online"
	"ogma/internal/app/core"
	"ogma/internal/testkit"
)

func changelogEN(t *testing.T) string {
	b, err := os.ReadFile(testkit.Path("CHANGELOG.md"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestNews(t *testing.T) {
	all := core.ReadNews(core.Changelog)
	if len(all) == 0 || all[0].Version != online.Version || len(all[0].Parts) == 0 {
		t.Fatalf("the changelog does not start with version %s", online.Version)
	}
	for _, n := range all {
		k := 0
		for _, p := range n.Parts {
			k += len(p.Items)
		}
		if k == 0 {
			t.Error("version without news:", n.Version)
		}
	}
	en := core.ReadNews(changelogEN(t))
	if len(en) != len(all) {
		t.Fatalf("CHANGELOG.md has %d versions, CHANGELOG.fr.md %d", len(en), len(all))
	}
	for i := range en {
		if en[i].Version != all[i].Version {
			t.Errorf("CHANGELOG.md: version %s instead of %s", en[i].Version, all[i].Version)
		}
	}
	load := func(dir string) *App { a := emptyApp(); a.Dir = dir; a.LoadSeen(); return a }
	show := func(a *App) (bool, int) { n := a.News(); return n["show"].(bool), len(n["list"].([]core.NewsVersion)) }

	d := t.TempDir() // first install
	if s, _ := show(load(d)); s {
		t.Error("announced on first install")
	}
	d = t.TempDir() // update from a version without this file
	os.WriteFile(filepath.Join(d, "config.json"), []byte("{}"), 0o644)
	a := load(d)
	if s, n := show(a); !s || n != 1 {
		t.Error("update not announced", s, n)
	}
	if s, _ := show(load(d)); !s {
		t.Error("forgotten before being seen")
	}
	a.MarkSeen()
	if s, n := show(load(d)); s || n != 1 {
		t.Error("announced twice", s, n)
	}
	os.WriteFile(a.SeenFile(), []byte("0.31.0\n"), 0o644) // several versions skipped
	if s, n := show(load(d)); !s || n < 3 {
		t.Error("skipped versions missing", s, n)
	}
	os.WriteFile(a.SeenFile(), []byte("99.0.0\n"), 0o644) // back to an older version
	if s, _ := show(load(d)); s {
		t.Error("announced after a downgrade")
	}
}

func TestWindowPage(t *testing.T) {
	p := string(core.WindowPage())
	if !strings.Contains(p, "<title>"+desktop.WinTitle()+"</title>") || !strings.Contains(p, `id="ver">`+online.Version+"<") {
		t.Error("version missing from the window")
	}
}
