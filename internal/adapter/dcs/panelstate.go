package dcs

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"time"

	"ogma/internal/adapter/desktop"
	"ogma/internal/adapter/store"
)

// Ogma's window in DCS: station, last message, phrase to say, frequencies and
// buttons. OgmaPanel.lua shows it as is; everything is decided here.

type PanelState struct {
	File  string `json:"-"`
	X, Y  int
	Dirty time.Time `json:"-"`
	Sent  string    `json:"-"`
	At    time.Time `json:"-"`
	Noted time.Time `json:"-"` // defect reported with the button
}

func LoadPanel(dir string) PanelState {
	s := PanelState{X: -1, Y: -1}
	b, _ := os.ReadFile(store.DataPath(dir, "dcs-window.json"))
	if json.Unmarshal(b, &s) != nil {
		s = PanelState{X: -1, Y: -1}
	}
	s.File = store.DataPath(dir, "dcs-window.json")
	return s
}

// On remembers the window's position (lock held).
func (s *PanelState) On(m ExportMsg) {
	if m.Kind() == KindMoved {
		s.X, s.Y, s.Dirty = int(m.X), int(m.Y), time.Now()
	}
}

const (
	PanelCols    = 46
	PanelButtons = 8
)

var PanelSizes = map[string]int{"petit": 14, "moyen": 16, "grand": 21}

// PanelKeys are the shortcuts offered; the name is the one DCS expects.
var PanelKeys = []string{"Ctrl+Shift+o", "Ctrl+Shift+g", "Ctrl+Alt+o", "Ctrl+Alt+g", ""}

var PanelFr = map[string]string{
	"affirm": "affirme", "negative": "négatif", "say again": "répétez", "standby": "attendez",
	"say altimeter": "demande le QNH", "say wind": "demande le vent", "say runway in use": "quelle est la piste en service",
	"going around": "remise de gaz", "runway in sight": "piste en vue", "inbound for landing": "arrivée pour atterrissage",
	"request vectors to final": "demande guidage radar", "radio check": "essai radio", "runway vacated": "piste dégagée",
	"request taxi to parking": "demande roulage vers le parking", "request start-up": "demande mise en route",
	"request taxi": "demande roulage", "ready for line-up": "prêt à m'aligner", "ready for departure": "prêt au départ",
}

// ---- Start with DCS --------------------------------------------------------

func startFile(profile string) string {
	return filepath.Join(profile, "Scripts", "Ogma", "start.txt")
}

// oldStartFile was read by the script of versions up to 0.47.1.
func oldStartFile(profile string) string {
	return filepath.Join(profile, "Scripts", "Ogma", "demarrer.txt")
}

// startFiles gives the files the installed script may read, which may not have been
// updated: both if it cannot be told.
func startFiles(profile string) []string {
	b, err := os.ReadFile(hookFile(profile))
	switch {
	case err != nil && !errors.Is(err, os.ErrNotExist):
		return []string{startFile(profile), oldStartFile(profile)}
	case err == nil && !bytes.Contains(b, []byte(filepath.Base(startFile(profile)))):
		return []string{oldStartFile(profile)}
	}
	return []string{startFile(profile)}
}

func WriteStart(profile string, on bool) error {
	if !on {
		return writeStart(profile, "")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return writeStart(profile, desktop.PlainPath(exe))
}

// writeStart gives the script the program to start, none if exe is empty.
func writeStart(profile, exe string) error {
	var errs []error
	use := startFiles(profile)
	for _, f := range []string{startFile(profile), oldStartFile(profile)} {
		if exe != "" && slices.Contains(use, f) {
			errs = append(errs, writeStartPath(f, exe))
		} else if err := os.Remove(f); err != nil && exe == "" && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func writeStartPath(f, exe string) error {
	if !desktop.StartPath.MatchString(exe) {
		os.Remove(f)
		return errors.New("le dossier d'Ogma contient un accent ou un signe que DCS ne sait pas lire : déplace-le")
	}
	if b, err := os.ReadFile(f); err == nil && string(b) == exe+"\r\n" {
		return nil
	}
	return store.ReplaceFile(f, []byte(exe+"\r\n"))
}
