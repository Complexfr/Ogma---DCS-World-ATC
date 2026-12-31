package dcs

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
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
	if m.K == "q" {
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

// startFiles gives the file read by the installed script, which may not have been
// updated, and the one to remove.
func startFiles(profile string) (f, other string) {
	f, other = startFile(profile), oldStartFile(profile)
	if b, err := os.ReadFile(hookFile(profile)); err == nil && !bytes.Contains(b, []byte(filepath.Base(f))) {
		return other, f
	}
	return f, other
}

func WriteStart(profile string, on bool) error {
	f, other := startFiles(profile)
	os.Remove(other)
	if !on {
		if err := os.Remove(f); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return writeStartPath(f, desktop.PlainPath(exe))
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
