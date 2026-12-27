package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStoreImport(t *testing.T) {
	defer func(r, b string) { updateRepo, bundled = r, b }(updateRepo, bundled)
	old, dir, exe := t.TempDir(), t.TempDir(), t.TempDir()
	put := func(p, s string) {
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, n := range []string{"config.json", "vols/a.json", "modeles/voix/ok", "modeles/lib-1/ok", "fenetre/x", "ogma.log", "modeles/v.telechargement"} {
		put(filepath.Join(old, n), n)
	}
	setStore(exe, old, dir)
	for n, want := range map[string]bool{"config.json": true, "vols/a.json": true, "modeles/voix/ok": true, "modeles/lib-1/ok": false, "fenetre/x": false, "ogma.log": false, "modeles/v.telechargement": false} {
		if b, err := os.ReadFile(filepath.Join(dir, n)); (err == nil) != want || want && string(b) != n {
			t.Error(n, err)
		}
		if _, err := os.Stat(filepath.Join(old, n)); err != nil {
			t.Error("original touché :", n)
		}
	}
	if updateRepo != "" {
		t.Error("la mise à jour en ligne doit rester coupée")
	}
	// Bibliothèques prises dans le paquet, les voix dans le dossier de données.
	if packs["lib"].ready(dir) {
		t.Error("bibliothèque absente annoncée prête")
	}
	put(filepath.Join(exe, "lib", "ok"), "")
	if !packs["lib"].ready(dir) || packs["tts"].path(dir) != filepath.Join(dir, "modeles", packs["tts"].Dir) {
		t.Error("mauvais dossiers")
	}
	// Une deuxième ouverture ne remplace pas les réglages.
	put(filepath.Join(dir, "config.json"), "nouveau")
	setStore(exe, old, dir)
	if b, _ := os.ReadFile(filepath.Join(dir, "config.json")); string(b) != "nouveau" {
		t.Error("réglages écrasés")
	}
}
