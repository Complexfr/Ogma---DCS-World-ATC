package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNews(t *testing.T) {
	all := readNews(changelog)
	if len(all) == 0 || all[0].Version != version || len(all[0].Parts) == 0 {
		t.Fatalf("le journal ne commence pas par la version %s", version)
	}
	for _, n := range all {
		k := 0
		for _, p := range n.Parts {
			k += len(p.Items)
		}
		if k == 0 {
			t.Error("version sans nouveauté :", n.Version)
		}
	}
	load := func(dir string) *App { a := &App{dir: dir}; a.loadSeen(); return a }
	show := func(a *App) (bool, int) { n := a.news(); return n["show"].(bool), len(n["list"].([]newsVersion)) }

	d := t.TempDir() // première installation
	if s, _ := show(load(d)); s {
		t.Error("annoncée à la première installation")
	}
	d = t.TempDir() // mise à jour depuis une version sans ce fichier
	os.WriteFile(filepath.Join(d, "config.json"), []byte("{}"), 0o644)
	a := load(d)
	if s, n := show(a); !s || n != 1 {
		t.Error("mise à jour non annoncée", s, n)
	}
	if s, _ := show(load(d)); !s {
		t.Error("oubliée avant d'avoir été vue")
	}
	a.markSeen()
	if s, n := show(load(d)); s || n != 1 {
		t.Error("annoncée deux fois", s, n)
	}
	os.WriteFile(a.seenFile(), []byte("0.31.0\n"), 0o644) // plusieurs versions sautées
	if s, n := show(load(d)); !s || n < 3 {
		t.Error("versions sautées absentes", s, n)
	}
	os.WriteFile(a.seenFile(), []byte("99.0.0\n"), 0o644) // retour à une version plus ancienne
	if s, _ := show(load(d)); s {
		t.Error("annoncée après un retour en arrière")
	}
}

func TestWindowPage(t *testing.T) {
	p := string(windowPage())
	if !strings.Contains(p, "<title>"+winTitle+"</title>") || !strings.Contains(p, `id="ver">`+version+"<") {
		t.Error("version absente de la fenêtre")
	}
}
