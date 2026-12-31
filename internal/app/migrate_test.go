package app

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"ogma/internal/adapter/store"
	"ogma/internal/domain/french"
)

// The files of a flight that could not be renamed are still read, listed and deleted.
func TestOldFlightFiles(t *testing.T) {
	a := newApp(t.TempDir())
	os.MkdirAll(store.FlightDir(a.dir), 0o755)
	base := filepath.Join(store.FlightDir(a.dir), "2026-12-01 10-00-00")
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
	for _, f := range []string{"flights/2026-12-01 10-00-00.rec", "flights/2026-12-02 10-00-00.json", "vols/2026-12-02 10-00-00.enreg", "vols/2026-12-03 10-00-00.trajet", "vols/2026-12-04 10-00-00.json"} {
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
	os.MkdirAll(filepath.Join(a.dir, "flights", "2026-12-05 10-00-00.json", "x"), 0o755)
	if a.clearFlights() == nil {
		t.Error("failure not reported")
	}
}

// Neither clearing nor the limit on the number of flights touches a file that is not a
// flight, even when the folder is a link to another one.
func TestFlightsLeaveOthers(t *testing.T) {
	a, away := newApp(t.TempDir()), t.TempDir()
	put := func(f string) string {
		os.MkdirAll(filepath.Dir(f), 0o755)
		if err := os.WriteFile(f, []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
		return f
	}
	stay := []string{put(filepath.Join(away, "settings.json")), put(filepath.Join(away, "song.enreg")), put(filepath.Join(a.dir, "flights", "001-personal.rec"))}
	gone := []string{put(filepath.Join(away, "2026-12-01 10-00-00.enreg")), put(filepath.Join(a.dir, "flights", "2025-01-01 10-00-00.rec"))}
	link := filepath.Join(a.dir, "vols")
	if runtime.GOOS == "windows" {
		if b, err := exec.Command("cmd", "/c", "mklink", "/J", link, away).CombinedOutput(); err != nil {
			t.Fatal(err, string(b))
		}
	} else if err := os.Symlink(away, link); err != nil {
		t.Fatal(err)
	}
	store.MigrateData(a.dir)
	for i := range maxFlights {
		put(filepath.Join(a.dir, "flights", fmt.Sprintf("2026-01-01 10-00-%02d.json", i)))
	}
	f := a.flight()
	f.Said, f.Dirty = 1, true
	a.saveFlight()
	if n := store.FlightIDs(a.dir, ".json"); len(n) != maxFlights || n[len(n)-1] != f.ID || store.Exists(gone[1]) {
		t.Error("limit not applied:", len(n))
	}
	if err := a.clearFlights(); err != nil || store.HasFlights(a.dir) {
		t.Error("flights left:", err)
	}
	for _, f := range stay {
		if !store.Exists(f) {
			t.Error("deleted:", f)
		}
	}
	if l, _ := filepath.Glob(filepath.Join(away, "2026-*")); len(l) > 0 {
		t.Error("flight left behind the link:", l)
	}
}

// What was cleared does not come back from an old copy at the next start.
func TestClearOldCopies(t *testing.T) {
	d := t.TempDir()
	for _, f := range []string{"calibration/1.wav", "calibration/results.json", "calibrage/1.wav", "calibrage/2.wav", "calibrage/resultats.json", "defects.jsonl", "defauts.jsonl"} {
		f = filepath.Join(d, filepath.FromSlash(f))
		os.MkdirAll(filepath.Dir(f), 0o755)
		os.WriteFile(f, []byte(`{"0":{"heard":"x"},"text":"old remark"}`), 0o644)
	}
	a := newApp(d)
	if err := a.calibClear(); err != nil {
		t.Error(err)
	}
	if err := a.clearDefects(); err != nil {
		t.Error(err)
	}
	a = newApp(d)
	a.loadCalib()
	if l := a.calibCases(); len(l) != 0 || len(a.calib) != 0 || len(readDefects(a.defectFile())) != 0 {
		t.Error("back after a restart:", len(l), a.calib)
	}
	if strings.Contains(a.reportText(), "old remark") {
		t.Error("old remark in the report")
	}
	// A failure is reported.
	os.MkdirAll(filepath.Join(d, "defauts.jsonl", "x"), 0o755)
	if a.clearDefects() == nil {
		t.Error("failure not reported")
	}
}

func TestReportInEnglish(t *testing.T) {
	for _, s := range []string{"DCS connecté", "DCS connecté, position bloquée", "DCS connecté, pas encore dans un avion", "DCS connecté, sans ta position", "DCS en pause", "DCS connecté par Tacview", "DCS non connecté", "DCS lancé, non connecté", "DCS non lancé",
		"absente", "à télécharger", "téléchargement", "chargement", "prête", "erreur : la voix de synthèse est absente", "Décollage de Batumi."} {
		if x := inEnglish(s); x == s || french.IsFrench(x) || strings.ContainsAny(x, "éèà") {
			t.Errorf("%q: %q", s, x)
		}
	}
	if w, x := reportLine("moi", "Batumi, prêt au départ"); w != "pilot" || x != "Batumi, prêt au départ" {
		t.Error("what was said is changed:", w, x)
	}
}
