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

// Deleting the flights leaves nothing behind: neither a recording without a summary,
// nor what could not leave the old folder.
func TestClearEveryFlight(t *testing.T) {
	a := newApp(t.TempDir())
	var l []string
	for _, f := range []string{"flights/2026-12-01.rec", "flights/2026-12-02.json", "vols/2026-12-02.enreg", "vols/2026-12-03.trajet", "vols/2026-12-04.json"} {
		f = filepath.Join(a.dir, filepath.FromSlash(f))
		os.MkdirAll(filepath.Dir(f), 0o755)
		os.WriteFile(f, []byte("{}"), 0o644)
		l = append(l, f)
	}
	if n := store.FlightIDs(a.dir, ".rec"); len(n) != 2 || recPath(a.dir, n[1]) != l[2] {
		t.Error("recordings not listed:", n)
	}
	if n := store.FlightFiles(a.dir, ".json"); len(n) != 2 || n[1] != l[4] {
		t.Error("flights not listed:", n)
	}
	if err := a.clearFlights(); err != nil {
		t.Error(err)
	}
	for _, f := range l {
		if store.Exists(f) {
			t.Error("left after deletion:", f)
		}
	}
	// A failure is reported.
	os.MkdirAll(filepath.Join(a.dir, "flights", "2026-12-05.json", "x"), 0o755)
	if a.clearFlights() == nil {
		t.Error("failure not reported")
	}
}
