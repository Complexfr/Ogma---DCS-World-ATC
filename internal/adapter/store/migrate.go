package store

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"regexp"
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

// Remove deletes a file of the data folder under both names, so that an old copy does
// not come back at the next start.
func Remove(dir, name string) error {
	var errs []error
	for _, n := range names(name) {
		if err := os.Remove(filepath.Join(dir, n)); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// names gives the current name of a file or folder, then the former one if there is
// one.
func names(name string) []string {
	if old := OldNames[name]; old != "" {
		return []string{name, old}
	}
	return []string{name}
}

// Folders gives the places where the files of a folder may be: the old one stays while
// some of its files could not be moved.
func Folders(dir, name string) (l []string) {
	for _, n := range names(name) {
		l = append(l, filepath.Join(dir, n))
	}
	return
}

func flightDirs(dir string) []string { return Folders(dir, "flights") }

// FlightID is the format of the name of a flight, its start time. Nothing else in the
// folder belongs to Ogma.
const FlightID = "2006-01-02 15-04-05"

// flightFile splits the name of a file of a flight; ext is empty if it is not one.
func flightFile(name string) (id, ext string) {
	x := filepath.Ext(name)
	id = strings.TrimSuffix(name, x)
	if _, err := time.Parse(FlightID, id); err != nil {
		return "", ""
	}
	for _, e := range flightExts {
		if slices.Contains(extNames(e), x) {
			return id, e
		}
	}
	return "", ""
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
	for _, d := range flightDirs(dir) {
		l, _ := os.ReadDir(d)
		for _, e := range l {
			if id, x := flightFile(e.Name()); x != "" && (ext == "" || x == ext) {
				ids = append(ids, id)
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

// ownFlightFiles lists every file of every flight. An error means that some may be
// missing.
func ownFlightFiles(dir string) (l []string, err error) {
	for _, d := range flightDirs(dir) {
		files, e := os.ReadDir(d)
		if e != nil && !errors.Is(e, os.ErrNotExist) {
			err = errors.Join(err, e)
		}
		for _, f := range files {
			if _, x := flightFile(f.Name()); x != "" {
				l = append(l, filepath.Join(d, f.Name()))
			}
		}
	}
	return
}

// HasFlights tells whether there is something for ClearFlights to delete.
func HasFlights(dir string) bool {
	l, err := ownFlightFiles(dir)
	return len(l) > 0 || err != nil
}

// ClearFlights deletes every flight, even one with only a recording.
func ClearFlights(dir string) error {
	l, err := ownFlightFiles(dir)
	for _, f := range l {
		if e := os.Remove(f); !errors.Is(e, os.ErrNotExist) {
			err = errors.Join(err, e)
		}
	}
	return err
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
	// ours gives the new name of a file or folder of Ogma, "" for the rest.
	merge := func(folder string, ours func(f string, e os.DirEntry) string) {
		old, name := filepath.Join(dir, OldNames[folder]), filepath.Join(dir, folder)
		if !ownDir(old) || !ownDir(name) {
			return
		}
		l, _ := os.ReadDir(old)
		for _, e := range l {
			f := filepath.Join(old, e.Name())
			if n := ours(f, e); n != "" {
				rename(f, filepath.Join(name, n))
			}
		}
		os.Remove(old) // only if it is now empty
	}
	inside := func(dir string, names ...string) {
		for _, n := range names {
			rename(filepath.Join(dir, OldNames[n]), filepath.Join(dir, n))
		}
	}
	// What is already in the new folder first: it wins over the old folder.
	for _, d := range flightDirs(dir) {
		l, _ := os.ReadDir(d)
		for _, e := range l {
			if id, x := flightFile(e.Name()); x != "" && filepath.Ext(e.Name()) != x {
				rename(filepath.Join(d, e.Name()), filepath.Join(d, id+x))
			}
		}
	}
	for _, d := range Folders(dir, "models") {
		inside(d, modelNames...)
	}
	for _, d := range Folders(dir, "calibration") {
		inside(d, "results.json")
	}
	merge("flights", func(_ string, e os.DirEntry) string {
		if id, x := flightFile(e.Name()); x != "" && e.Type().IsRegular() {
			return id + x
		}
		return ""
	})
	merge("calibration", func(_ string, e os.DirEntry) string {
		if n := newName(e.Name()); e.Type().IsRegular() && (n == "results.json" || reTake.MatchString(n)) {
			return n
		}
		return ""
	})
	// A voice pack moves as a whole, and only if it is complete.
	merge("models", func(f string, e os.DirEntry) string {
		if ownDir(f) && Exists(filepath.Join(f, "ok")) {
			return newName(e.Name())
		}
		return ""
	})
	for name := range OldNames {
		if name != "results.json" && !slices.Contains(modelNames, name) {
			inside(dir, name)
		}
	}
}

// modelNames are the voice packs renamed in the models folder.
var modelNames = []string{"voice-libritts", "voice-upmc", "listen-parakeet-110m", "listen-parakeet-0.6b-v2", "listen-parakeet-0.6b-v3"}

// reTake is the name of a phrase read in "Test my voice".
var reTake = regexp.MustCompile(`^\d+\.wav$`)

// newName gives the current name of a file or folder.
func newName(old string) string {
	for name, o := range OldNames {
		if o == old {
			return name
		}
	}
	return old
}
