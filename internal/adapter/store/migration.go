package store

import (
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"ogma/internal/config"
)

// migration gives the files of a data folder their English names.
type migration struct {
	dir   string
	until time.Time // the version just replaced is closing: no more tries after that
}

// MigrateData gives the files of the data folder their English names. Nothing is
// overwritten or deleted. If both names exist, as after going back to an old
// version, Ogma's own files join the new folder unless it already has them; the
// rest stays where it is.
func MigrateData(dir string) {
	m := migration{dir, time.Now().Add(config.Files.MoveMax)}
	for name := range OldNames {
		if name != "results.json" && !slices.Contains(modelNames, name) {
			m.rename(filepath.Join(dir, OldNames[name]), filepath.Join(dir, name))
		}
	}
	m.flights()
	m.settle("calibration", names("results.json"), regular)
	for i := range 99 {
		m.settle("calibration", []string{strconv.Itoa(i+1) + ".wav"}, regular)
	}
	m.models()
	for _, n := range []string{"flights", "calibration", "models"} {
		if old := filepath.Join(dir, OldNames[n]); ownDir(old) {
			os.Remove(old) // only if it is empty
		}
	}
}

// rename waits for a file still in use, and never replaces another one.
func (m migration) rename(old, name string) {
	for there(old) && !there(name) {
		err := os.Rename(old, name)
		if err == nil {
			return
		}
		if time.Now().After(m.until) {
			log.Printf("data: %s keeps its old name: %v", filepath.Base(old), err)
			return
		}
		time.Sleep(config.Files.MoveRetry)
	}
	if there(old) && there(name) {
		log.Printf("data: %s left aside, %s is already there", filepath.Base(old), filepath.Base(name))
	}
}

// settle gives a file of a folder its place and its name. If there are several, the
// one Ogma reads is chosen before anything moves, even if it is in use: names are in
// order of preference, and the new folder comes before the old one.
func (m migration) settle(folder string, names []string, ours func(f string) bool) {
	var found []string
	for _, d := range folders(m.dir, folder) {
		for _, n := range names {
			if f := filepath.Join(d, n); ours(f) {
				found = append(found, f)
			}
		}
	}
	if len(found) == 0 {
		return
	}
	f, to := found[0], filepath.Join(DataPath(m.dir, folder), names[0])
	if f != to && (filepath.Dir(f) == filepath.Dir(to) || ownDir(filepath.Dir(f)) && ownDir(filepath.Dir(to))) {
		m.rename(f, to)
	}
	for _, x := range found[1:] {
		log.Printf("data: %s left aside, there is a more recent one", filepath.Base(x))
	}
}

func (m migration) flights() {
	for _, x := range flightExts {
		for _, id := range FlightIDs(m.dir, x) {
			var l []string
			for _, n := range extNames(x) {
				l = append(l, id+n)
			}
			m.settle("flights", l, regular)
		}
	}
}

func (m migration) models() {
	for _, n := range modelNames {
		m.settle("models", names(n), wholePack)
	}
	libs, _ := filepath.Glob(filepath.Join(m.dir, OldNames["models"], "lib-*"))
	for _, f := range libs {
		m.settle("models", []string{filepath.Base(f)}, wholePack)
	}
}

// regular tells whether f is a real file, not a link.
func regular(f string) bool {
	st, err := os.Lstat(f)
	return err == nil && st.Mode().IsRegular()
}

// wholePack: a voice pack moves as a whole, and only if it is complete.
func wholePack(f string) bool { return ownDir(f) && Exists(filepath.Join(f, "ok")) }
