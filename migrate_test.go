package main

import (
	"os"
	"path/filepath"
	"testing"
)

// An existing install keeps its data when the files get their English names.
func TestMigrateData(t *testing.T) {
	d := t.TempDir()
	put := func(name, s string) {
		f := filepath.Join(d, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(f), 0o755)
		if err := os.WriteFile(f, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want := map[string]string{
		"calibrage/1.wav": "calibration/1.wav", "calibrage/resultats.json": "calibration/results.json",
		"campagne.json": "campaign.json", "fenetre-dcs.json": "dcs-window.json", "defauts.jsonl": "defects.jsonl",
		"vols/a.json": "flights/a.json", "vols/a.enreg": "flights/a.rec", "vols/a.rejoue": "flights/a.rerun", "vols/a.trajet": "flights/a.trail",
		"apprentissage.json": "learned.json", "carnet.json": "logbook.json", "phrases-incomprises.jsonl": "not-understood.jsonl",
		"tir.json": "range.json", "version-vue.txt": "seen-version.txt", "phrases-communes.json": "shared-phrases.json",
		"escadrille.json": "squadron.json", "fenetre/x": "window/x",
		"modeles/voix-libritts/ok": "models/voice-libritts/ok", "modeles/voix-upmc/ok": "models/voice-upmc/ok",
		"modeles/ecoute-parakeet-0.6b-v2/ok": "models/listen-parakeet-0.6b-v2/ok", "modeles/ecoute-parakeet-0.6b-v3/ok": "models/listen-parakeet-0.6b-v3/ok",
		"modeles/ecoute-parakeet-110m/ok": "models/listen-parakeet-110m/ok", "modeles/lib-2.0.4/ok": "models/lib-2.0.4/ok",
		"config.json": "config.json", "checklists.txt": "checklists.txt", "procedures.txt": "procedures.txt",
	}
	for old := range want {
		put(old, old)
	}
	for range 2 { // the second start has nothing left to do
		migrateData(d)
		n := 0
		filepath.WalkDir(d, func(_ string, e os.DirEntry, _ error) error {
			if !e.IsDir() {
				n++
			}
			return nil
		})
		if n != len(want) {
			t.Errorf("%d files instead of %d", n, len(want))
		}
		for old, name := range want {
			if b, err := os.ReadFile(filepath.Join(d, filepath.FromSlash(name))); err != nil || string(b) != old {
				t.Errorf("%s: %q, %v", name, b, err)
			}
		}
	}
	for k, p := range packs {
		if p.Dir != "lib-2.0.4" && !p.ready(d) {
			t.Error("voice pack to download again:", k)
		}
	}

	// A new file already there is never overwritten.
	put("carnet.json", "old")
	migrateData(d)
	if b, _ := os.ReadFile(filepath.Join(d, "logbook.json")); string(b) != "carnet.json" {
		t.Errorf("overwritten: %s", b)
	}
}

// A file still in use keeps its old name, and Ogma goes on using it.
func TestDataPath(t *testing.T) {
	d := t.TempDir()
	if p := dataPath(d, "logbook.json"); filepath.Base(p) != "logbook.json" {
		t.Error("new install:", p)
	}
	os.WriteFile(filepath.Join(d, "carnet.json"), nil, 0o644)
	if p := dataPath(d, "logbook.json"); filepath.Base(p) != "carnet.json" {
		t.Error("not renamed yet:", p)
	}
	migrateData(d)
	if p := dataPath(d, "logbook.json"); filepath.Base(p) != "logbook.json" {
		t.Error("renamed:", p)
	}
}

// Going back to 0.47.1 then updating again leaves both names: the folders merge.
func TestMigrateMerge(t *testing.T) {
	d := t.TempDir()
	put := func(name, s string) {
		f := filepath.Join(d, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(f), 0o755)
		os.WriteFile(f, []byte(s), 0o644)
	}
	put("flights/b.json", "new")
	put("flights/c.json", "kept")
	put("vols/a.json", "old")
	put("vols/a.enreg", "old")
	put("vols/c.json", "conflict")
	os.MkdirAll(filepath.Join(d, "models"), 0o755)
	put("modeles/voix-libritts/ok", "")
	if !packs["tts"].ready(d) {
		t.Error("voice hidden by an empty folder")
	}
	migrateData(d)
	for name, want := range map[string]string{"flights/a.json": "old", "flights/a.rec": "old", "flights/b.json": "new", "flights/c.json": "kept", "vols/c.json": "conflict"} {
		if b, err := os.ReadFile(filepath.Join(d, filepath.FromSlash(name))); err != nil || string(b) != want {
			t.Errorf("%s: %q, %v", name, b, err)
		}
	}
	if !packs["tts"].ready(d) || exists(filepath.Join(d, "modeles")) {
		t.Error("voices not merged")
	}
}

// The files of a flight that could not be renamed are still read, listed and deleted.
func TestOldFlightFiles(t *testing.T) {
	a := newApp(t.TempDir())
	os.MkdirAll(flightDir(a.dir), 0o755)
	base := filepath.Join(flightDir(a.dir), "2026-12-01-1000")
	for _, x := range []string{".json", ".enreg", ".rejoue", ".trajet"} {
		os.WriteFile(base+x, []byte("{}"), 0o644)
	}
	id := filepath.Base(base)
	if recPath(a.dir, id) != base+".enreg" || rerunPath(a.dir, id) != base+".rejoue" || trailPath(a.dir, id) != base+".trajet" {
		t.Error("old extensions not read")
	}
	if l := flightIDs(a.dir, ".rec"); len(l) != 1 || l[0] != id || !rerunNeeded(a.dir, "") {
		t.Error("recording not listed:", l)
	}
	a.clearFlights()
	if l, _ := os.ReadDir(flightDir(a.dir)); len(l) != 0 {
		t.Error("files left after deletion:", l)
	}
}
