package store

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Up to version 0.47.1 the files of the data folder had French names. They are
// renamed at startup; one that is still in use keeps its old name until the next
// start, and DataPath finds it either way.

// OldNames gives the former name of each file or folder.
var OldNames = map[string]string{
	"calibration":             "calibrage",
	"campaign.json":           "campagne.json",
	"dcs-window.json":         "fenetre-dcs.json",
	"defects.jsonl":           "defauts.jsonl",
	"flights":                 "vols",
	"learned.json":            "apprentissage.json",
	"logbook.json":            "carnet.json",
	"models":                  "modeles",
	"not-understood.jsonl":    "phrases-incomprises.jsonl",
	"range.json":              "tir.json",
	"seen-version.txt":        "version-vue.txt",
	"shared-phrases.json":     "phrases-communes.json",
	"squadron.json":           "escadrille.json",
	"window":                  "fenetre",
	"results.json":            "resultats.json",          // in calibration
	"voice-libritts":          "voix-libritts",           // in models
	"voice-upmc":              "voix-upmc",               // in models
	"listen-parakeet-110m":    "ecoute-parakeet-110m",    // in models
	"listen-parakeet-0.6b-v2": "ecoute-parakeet-0.6b-v2", // in models
	"listen-parakeet-0.6b-v3": "ecoute-parakeet-0.6b-v3", // in models
}

// OldExts gives the former extension of the files of a flight.
var OldExts = map[string]string{".rec": ".enreg", ".rerun": ".rejoue", ".trail": ".trajet"}

func Exists(f string) bool { _, err := os.Stat(f); return err == nil }

// DataPath gives the path of a file or folder in dir, under its former name if it
// could not be renamed yet.
func DataPath(dir, name string) string {
	p := filepath.Join(dir, name)
	if old := OldNames[name]; old != "" && !Exists(p) && Exists(filepath.Join(dir, old)) {
		return filepath.Join(dir, old)
	}
	return p
}

// savedFile is one file of the data folder.
type savedFile string

func DataFile(dir, name string) savedFile { return savedFile(DataPath(dir, name)) }

func (f savedFile) Load() ([]byte, error) { return os.ReadFile(string(f)) }
func (f savedFile) Save(b []byte) error   { return ReplaceFile(string(f), b) }

// flightDirs gives the folders that may hold flights: the old one stays while some of
// its files could not be moved.
func flightDirs(dir string) []string {
	return []string{filepath.Join(dir, "flights"), filepath.Join(dir, OldNames["flights"])}
}

// flightExts are the kinds of files a flight has.
var flightExts = []string{".json", ".trail", ".rec", ".rerun"}

// extNames gives the current extension, then the former one if there is one.
func extNames(ext string) []string {
	if old := OldExts[ext]; old != "" {
		return []string{ext, old}
	}
	return []string{ext}
}

// FlightPath gives the path of a file of flight id, wherever and under whatever
// extension an older version left it.
func FlightPath(dir, id, ext string) string {
	for _, d := range flightDirs(dir) {
		for _, x := range extNames(ext) {
			if f := filepath.Join(d, id+x); Exists(f) {
				return f
			}
		}
	}
	return filepath.Join(FlightDir(dir), id+ext)
}

// FlightIDs lists the flights that have a file of this kind, or of any kind if ext
// is empty, oldest first.
func FlightIDs(dir, ext string) (ids []string) {
	exts := flightExts
	if ext != "" {
		exts = []string{ext}
	}
	for _, d := range flightDirs(dir) {
		for _, e := range exts {
			for _, x := range extNames(e) {
				l, _ := filepath.Glob(filepath.Join(d, "*"+x))
				for _, f := range l {
					ids = append(ids, strings.TrimSuffix(filepath.Base(f), x))
				}
			}
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

// FlightFiles gives the paths of the files of this kind, oldest flight first.
func FlightFiles(dir, ext string) (l []string) {
	for _, id := range FlightIDs(dir, ext) {
		l = append(l, FlightPath(dir, id, ext))
	}
	return
}

// DeleteFlight deletes every file of a flight.
func DeleteFlight(dir, id string) error {
	var errs []error
	for _, d := range flightDirs(dir) {
		for _, e := range flightExts {
			for _, x := range extNames(e) {
				if err := os.Remove(filepath.Join(d, id+x)); err != nil && !errors.Is(err, os.ErrNotExist) {
					errs = append(errs, err)
				}
			}
		}
	}
	return errors.Join(errs...)
}

// there tells whether the name is taken, even by a broken link.
func there(f string) bool { _, err := os.Lstat(f); return err == nil }

// ownDir tells whether f is a real folder: what is behind a link or a junction is
// not moved.
func ownDir(f string) bool {
	st, err := os.Lstat(f)
	return err == nil && st.Mode().Type() == os.ModeDir
}

// MigrateData gives the files of the data folder their English names. Nothing is
// overwritten or deleted. If both names exist, as after going back to an old
// version, Ogma's own files join the new folder unless it already has them; the
// rest stays where it is.
func MigrateData(dir string) {
	until := time.Now().Add(3 * time.Second) // the version just replaced is closing
	rename := func(old, name string) {
		for there(old) && !there(name) {
			err := os.Rename(old, name)
			if err == nil {
				return
			}
			if time.Now().After(until) {
				log.Printf("data: %s keeps its old name: %v", filepath.Base(old), err)
				return
			}
			time.Sleep(200 * time.Millisecond)
		}
		if there(old) && there(name) {
			log.Printf("data: %s left aside, %s is already there", filepath.Base(old), filepath.Base(name))
		}
	}
	merge := func(folder string, ours func(f string, e os.DirEntry) bool) {
		old, name := filepath.Join(dir, OldNames[folder]), filepath.Join(dir, folder)
		if !ownDir(old) || !ownDir(name) {
			return
		}
		l, _ := os.ReadDir(old)
		for _, e := range l {
			if f := filepath.Join(old, e.Name()); ours(f, e) {
				rename(f, filepath.Join(name, newName(e.Name())))
			}
		}
		os.Remove(old) // only if it is now empty
	}
	file := func(exts ...string) func(string, os.DirEntry) bool {
		return func(f string, e os.DirEntry) bool {
			return e.Type().IsRegular() && slices.Contains(exts, filepath.Ext(f))
		}
	}
	var exts []string
	for _, x := range flightExts {
		exts = append(exts, extNames(x)...)
	}
	merge("flights", file(exts...))
	merge("calibration", file(".wav", ".json"))
	// A voice pack moves as a whole, and only if it is complete.
	merge("models", func(f string, _ os.DirEntry) bool { return ownDir(f) && Exists(filepath.Join(f, "ok")) })
	all := func(dir string) {
		for name, old := range OldNames {
			rename(filepath.Join(dir, old), filepath.Join(dir, name))
		}
	}
	all(dir)
	all(DataPath(dir, "models"))
	all(DataPath(dir, "calibration"))
	for ext, old := range OldExts {
		l, _ := filepath.Glob(filepath.Join(FlightDir(dir), "*"+old))
		for _, f := range l {
			rename(f, strings.TrimSuffix(f, old)+ext)
		}
	}
}

// newName gives the current name of a file or folder.
func newName(old string) string {
	for name, o := range OldNames {
		if o == old {
			return name
		}
	}
	return old
}
