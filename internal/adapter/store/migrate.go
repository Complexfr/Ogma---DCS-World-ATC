package store

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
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
		errs = append(errs, remove(filepath.Join(dir, n)))
	}
	return errors.Join(errs...)
}

// remove deletes a file, with what an interrupted save may have left. A missing file is
// not an error.
func remove(f string) error {
	var errs []error
	for _, x := range []string{f, f + tmpExt} {
		if err := os.Remove(x); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// RemoveIn deletes files of a folder of the data folder, wherever they are.
func RemoveIn(dir, folder string, files ...string) error {
	var errs []error
	for _, d := range folders(dir, folder) {
		if _, err := readDir(d); err != nil {
			errs = append(errs, err)
			continue
		}
		for _, f := range files {
			errs = append(errs, Remove(d, f))
		}
	}
	return errors.Join(errs...)
}

// PathIn gives the path of a file of a folder of the data folder, wherever and under
// whatever name an older version left it.
func PathIn(dir, folder, name string) string {
	for _, d := range folders(dir, folder) {
		for _, n := range names(name) {
			if f := filepath.Join(d, n); Exists(f) {
				return f
			}
		}
	}
	return filepath.Join(DataPath(dir, folder), name)
}

// readDir lists a folder that may not exist. A link whose destination is missing, such
// as an unplugged disk, is an error: its files are only out of reach.
func readDir(d string) ([]os.DirEntry, error) {
	l, err := os.ReadDir(d)
	if errors.Is(err, os.ErrNotExist) && !there(d) {
		err = nil
	}
	return l, err
}

// names gives the current name of a file or folder, then the former one if there is
// one.
func names(name string) []string {
	if old := OldNames[name]; old != "" {
		return []string{name, old}
	}
	return []string{name}
}

// folders gives the places where the files of a folder may be: the old one stays while
// some of its files could not be moved.
func folders(dir, name string) (l []string) {
	for _, n := range names(name) {
		l = append(l, filepath.Join(dir, n))
	}
	return
}

func flightDirs(dir string) []string { return folders(dir, "flights") }

// FlightID is the format of the name of a flight, its start time. Nothing else in the
// folder belongs to Ogma.
const FlightID = "2006-01-02 15-04-05"

// flightFile splits the name of a file of a flight; ext is empty if it is not one.
func flightFile(name string) (id, ext string) {
	x := filepath.Ext(name)
	id = strings.TrimSuffix(name, x)
	if t, err := time.Parse(FlightID, id); err != nil || t.Format(FlightID) != id { // Parse alone is lenient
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
				errs = append(errs, remove(filepath.Join(d, id+x)))
			}
		}
	}
	return errors.Join(errs...)
}

// ownFlightFiles lists every file of every flight. An error means that some may be
// missing.
func ownFlightFiles(dir string) (l []string, err error) {
	for _, d := range flightDirs(dir) {
		files, e := readDir(d)
		err = errors.Join(err, e)
		for _, f := range files {
			if _, x := flightFile(strings.TrimSuffix(f.Name(), tmpExt)); x != "" {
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

// ClearFlights deletes every flight, even one with only a recording. It looks again
// until nothing is left: the replay runs in another program and may just have written.
func ClearFlights(dir string) error {
	for {
		l, err := ownFlightFiles(dir)
		for _, f := range l {
			err = errors.Join(err, remove(f))
		}
		if len(l) == 0 || err != nil {
			return err
		}
	}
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
	for name := range OldNames {
		if name != "results.json" && !slices.Contains(modelNames, name) {
			rename(filepath.Join(dir, OldNames[name]), filepath.Join(dir, name))
		}
	}
	// settle gives a file of a folder its place and its name. If there are several, the
	// one Ogma reads is chosen before anything moves, even if it is in use: names are in
	// order of preference, and the new folder comes before the old one.
	settle := func(folder string, names []string, ours func(f string) bool) {
		var found []string
		for _, d := range folders(dir, folder) {
			for _, n := range names {
				if f := filepath.Join(d, n); ours(f) {
					found = append(found, f)
				}
			}
		}
		if len(found) == 0 {
			return
		}
		f, to := found[0], filepath.Join(DataPath(dir, folder), names[0])
		if f != to && (filepath.Dir(f) == filepath.Dir(to) || ownDir(filepath.Dir(f)) && ownDir(filepath.Dir(to))) {
			rename(f, to)
		}
		for _, x := range found[1:] {
			log.Printf("data: %s left aside, there is a more recent one", filepath.Base(x))
		}
	}
	file := func(f string) bool {
		st, err := os.Lstat(f)
		return err == nil && st.Mode().IsRegular()
	}
	// A voice pack moves as a whole, and only if it is complete.
	pack := func(f string) bool { return ownDir(f) && Exists(filepath.Join(f, "ok")) }
	for _, x := range flightExts {
		for _, id := range FlightIDs(dir, x) {
			var l []string
			for _, n := range extNames(x) {
				l = append(l, id+n)
			}
			settle("flights", l, file)
		}
	}
	settle("calibration", names("results.json"), file)
	for i := range 99 {
		settle("calibration", []string{strconv.Itoa(i+1) + ".wav"}, file)
	}
	for _, n := range modelNames {
		settle("models", names(n), pack)
	}
	libs, _ := filepath.Glob(filepath.Join(dir, OldNames["models"], "lib-*"))
	for _, f := range libs {
		settle("models", []string{filepath.Base(f)}, pack)
	}
	for _, n := range []string{"flights", "calibration", "models"} {
		if old := filepath.Join(dir, OldNames[n]); ownDir(old) {
			os.Remove(old) // only if it is empty
		}
	}
}

// modelNames are the voice packs renamed in the models folder.
var modelNames = []string{"voice-libritts", "voice-upmc", "listen-parakeet-110m", "listen-parakeet-0.6b-v2", "listen-parakeet-0.6b-v3"}
