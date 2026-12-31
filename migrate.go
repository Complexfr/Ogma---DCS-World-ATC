package main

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
// start, and dataPath finds it either way.

// oldNames gives the former name of each file or folder.
var oldNames = map[string]string{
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

// oldExts gives the former extension of the files of a flight.
var oldExts = map[string]string{".rec": ".enreg", ".rerun": ".rejoue", ".trail": ".trajet"}

func exists(f string) bool { _, err := os.Stat(f); return err == nil }

// dataPath gives the path of a file or folder in dir, under its former name if it
// could not be renamed yet.
func dataPath(dir, name string) string {
	p := filepath.Join(dir, name)
	if old := oldNames[name]; old != "" && !exists(p) && exists(filepath.Join(dir, old)) {
		return filepath.Join(dir, old)
	}
	return p
}

// flightPath gives the path of a file of flight id, under its former extension if
// it could not be renamed yet.
func flightPath(dir, id, ext string) string {
	p := filepath.Join(flightDir(dir), id)
	if old := oldExts[ext]; old != "" && !exists(p+ext) && exists(p+old) {
		return p + old
	}
	return p + ext
}

// flightIDs lists the flights that have a file of this kind, oldest first.
func flightIDs(dir, ext string) (ids []string) {
	for _, x := range []string{ext, oldExts[ext]} {
		if x == "" {
			continue
		}
		l, _ := filepath.Glob(filepath.Join(flightDir(dir), "*"+x))
		for _, f := range l {
			ids = append(ids, strings.TrimSuffix(filepath.Base(f), x))
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

func isDir(f string) bool { st, err := os.Stat(f); return err == nil && st.IsDir() }

// migrateData gives the files of the data folder their English names. Nothing is
// overwritten or deleted: if both names exist, as after going back to an old
// version, folders are merged and a file already there is kept.
func migrateData(dir string) {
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
		for exists(old) && !exists(name) {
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
		if exists(old) && exists(name) {
			log.Printf("data: %s left aside, %s is already there", filepath.Base(old), filepath.Base(name))
		}
	}
	all := func(dir string) {
		for name, old := range oldNames {
			rename(filepath.Join(dir, old), filepath.Join(dir, name))
		}
	}
	all(dir)
	all(dataPath(dir, "models"))
	all(dataPath(dir, "calibration"))
	for ext, old := range oldExts {
		l, _ := filepath.Glob(filepath.Join(flightDir(dir), "*"+old))
		for _, f := range l {
			rename(f, strings.TrimSuffix(f, old)+ext)
		}
	}
}
