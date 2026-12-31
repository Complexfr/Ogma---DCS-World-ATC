package main

import (
	"log"
	"os"
	"path/filepath"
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

// migrateData gives the files of the data folder their English names. Nothing is
// overwritten or deleted.
func migrateData(dir string) {
	until := time.Now().Add(3 * time.Second) // the version just replaced is closing
	rename := func(old, name string) {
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
