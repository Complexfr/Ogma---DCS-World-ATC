package store

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// A file still in use keeps its old name, and Ogma goes on using it.
func TestDataPath(t *testing.T) {
	d := t.TempDir()
	if p := DataPath(d, "logbook.json"); filepath.Base(p) != "logbook.json" {
		t.Error("new install:", p)
	}
	os.WriteFile(filepath.Join(d, "carnet.json"), nil, 0o644)
	if p := DataPath(d, "logbook.json"); filepath.Base(p) != "carnet.json" {
		t.Error("not renamed yet:", p)
	}
	MigrateData(d)
	if p := DataPath(d, "logbook.json"); filepath.Base(p) != "logbook.json" {
		t.Error("renamed:", p)
	}
}

// Only Ogma's own files join the new folder, and nothing behind a link moves.
func TestMigrateOnlyOurs(t *testing.T) {
	d, away := t.TempDir(), t.TempDir()
	put := func(f string) {
		os.MkdirAll(filepath.Dir(f), 0o755)
		if err := os.WriteFile(f, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	stay := []string{filepath.Join(away, "photo.jpg"), filepath.Join(away, "pack", "ok"), filepath.Join(d, "vols", "notes.txt"), filepath.Join(d, "vols", "mine", "a.json"), filepath.Join(d, "vols", "song.enreg")}
	for _, f := range stay {
		put(f)
	}
	put(filepath.Join(d, "vols", "2026-12-01 10-00-00.enreg"))
	os.Mkdir(filepath.Join(d, "flights"), 0o755)
	os.Mkdir(filepath.Join(d, "models"), 0o755)
	link := filepath.Join(d, "modeles")
	if runtime.GOOS == "windows" { // a junction needs no special right
		if b, err := exec.Command("cmd", "/c", "mklink", "/J", link, away).CombinedOutput(); err != nil {
			t.Fatal(err, string(b))
		}
	} else if err := os.Symlink(away, link); err != nil {
		t.Fatal(err)
	}
	MigrateData(d)
	for _, f := range stay {
		if !Exists(f) {
			t.Error("moved:", f)
		}
	}
	if !Exists(filepath.Join(d, "flights", "2026-12-01 10-00-00.rec")) {
		t.Error("recording not moved")
	}
}
