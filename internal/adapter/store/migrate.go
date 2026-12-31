package store

import (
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

// FlightPath gives the path of a file of flight id, under its former extension if
// it could not be renamed yet.
func FlightPath(dir, id, ext string) string {
	p := filepath.Join(FlightDir(dir), id)
	if old := OldExts[ext]; old != "" && !Exists(p+ext) && Exists(p+old) {
		return p + old
	}
	return p + ext
}

// FlightIDs lists the flights that have a file of this kind, oldest first.
func FlightIDs(dir, ext string) (ids []string) {
	for _, x := range []string{ext, OldExts[ext]} {
		if x == "" {
			continue
		}
		l, _ := filepath.Glob(filepath.Join(FlightDir(dir), "*"+x))
		for _, f := range l {
			ids = append(ids, strings.TrimSuffix(filepath.Base(f), x))
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

func isDir(f string) bool { st, err := os.Stat(f); return err == nil && st.IsDir() }

// MigrateData gives the files of the data folder their English names. Nothing is
// overwritten or deleted: if both names exist, as after going back to an old
// version, folders are merged and a file already there is kept.
func MigrateData(dir string) {
	until := time.Now().Add(3 * time.Second) // the version just replaced is closing
	var rename func(old, name string)
	rename = func(old, name string) {
		if isDir(old) && isDir(name) {
			l, _ := os.ReadDir(old)
			for _, e := range l {
				rename(filepath.Join(old, e.Name()), filepath.Join(name, e.Name()))
			}
			os.Remove(old) // only if it is now empty
			return
		}
		for Exists(old) && !Exists(name) {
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
		if Exists(old) && Exists(name) {
			log.Printf("data: %s left aside, %s is already there", filepath.Base(old), filepath.Base(name))
		}
	}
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
