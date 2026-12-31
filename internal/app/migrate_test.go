package app

import (
	"os"
	"path/filepath"
	"testing"

	"ogma/internal/adapter/store"
)

// The files of a flight that could not be renamed are still read, listed and deleted.
func TestOldFlightFiles(t *testing.T) {
	a := newApp(t.TempDir())
	os.MkdirAll(store.FlightDir(a.dir), 0o755)
	base := filepath.Join(store.FlightDir(a.dir), "2026-12-01-1000")
	for _, x := range []string{".json", ".enreg", ".rejoue", ".trajet"} {
		os.WriteFile(base+x, []byte("{}"), 0o644)
	}
	id := filepath.Base(base)
	if recPath(a.dir, id) != base+".enreg" || rerunPath(a.dir, id) != base+".rejoue" || trailPath(a.dir, id) != base+".trajet" {
		t.Error("old extensions not read")
	}
	if l := store.FlightIDs(a.dir, ".rec"); len(l) != 1 || l[0] != id || !rerunNeeded(a.dir, "") {
		t.Error("recording not listed:", l)
	}
	a.clearFlights()
	if l, _ := os.ReadDir(store.FlightDir(a.dir)); len(l) != 0 {
		t.Error("files left after deletion:", l)
	}
}
