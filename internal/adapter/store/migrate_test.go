package store

import (
	"os"
	"path/filepath"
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
