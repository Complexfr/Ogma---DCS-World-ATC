package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"ogma/internal/adapter/online"
	"ogma/internal/adapter/store"
	"ogma/internal/app/cockpit"
	"ogma/internal/app/radio"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
)

// Sharing: the settings common to a squadron in a single file. Nothing personal
// goes into it: no callsign, name, keys, sound or password.

const (
	shareTag  = "Ogma, réglages partagés"
	shareMax  = 1 << 19
	shareText = 1 << 17
)

type shareRaid struct {
	Map  string    `json:"map"`
	Name string    `json:"name"`
	Lat  float64   `json:"lat"`
	Lon  float64   `json:"lon"`
	TOT  time.Time `json:"tot"`
}

// Realism settings: those that change the game for everyone, not each player's comfort.
var realNames = []struct{ key, name string }{
	{"realFreq", "Chaque position n'entend que sa fréquence"},
	{"range", "Portée radio réaliste"},
	{"slips", "Erreurs du contrôleur"},
	{"presets", "Canaux chez les militaires"},
	{"relief", "Relève des contrôleurs"},
	{"moods", "Caractère des contrôleurs"},
	{"missions", "Missions à la radio"},
}

type sharePart struct {
	Key  string   `json:"key"`
	Name string   `json:"name"`
	Info []string `json:"info"`
	Warn string   `json:"warn,omitempty"`
}

// shareAll gathers everything that can be shared.
func (a *App) shareAll() shareFile {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	c := a.Cfg
	s := shareFile{Ogma: shareTag, Version: online.Version, Theatre: c.Field, Lang: c.Lang, SrsAddr: c.SrsAddr, Real: map[string]bool{}}
	b, _ := json.Marshal(c)
	all := map[string]any{}
	json.Unmarshal(b, &all)
	for _, r := range realNames {
		s.Real[r.key], _ = all[r.key].(bool)
	}
	if s.Lang == "" {
		s.Lang = "en"
	}
	if host, _, err := net.SplitHostPort(s.SrsAddr); err != nil || host == "127.0.0.1" || host == "localhost" {
		s.SrsAddr = "" // your own PC: useless to others
	}
	if n := c.Auth; n.Table != "" || n.Ramrod != "" || n.Sign != "" {
		s.Auth = &n
	}
	if r := a.E.Air.Raid; r != nil && !r.Over && r.TOT.After(a.E.Now()) {
		s.Raid = &shareRaid{r.Map, r.Name, r.Lat, r.Lon, r.TOT.UTC()}
	}
	read := func(n string) string {
		b, err := os.ReadFile(filepath.Join(a.Dir, n))
		if err != nil || len(b) > shareText || !utf8.Valid(b) {
			return ""
		}
		return string(b)
	}
	s.Checks, s.Procedure = read("checklists.txt"), read("procedures.txt")
	return s
}

// readShare reads a received file and drops what is not valid.
func readShare(b []byte) (s shareFile, err error) {
	if len(b) > shareMax {
		return s, errors.New("ce fichier est trop gros")
	}
	b = []byte(strings.TrimPrefix(string(b), "\ufeff"))
	if json.Unmarshal(b, &s) != nil || s.Ogma != shareTag {
		return shareFile{}, errors.New("ce n'est pas un fichier de réglages Ogma")
	}
	s.Version = model.PlainName(s.Version, 16)
	maps := map[string]bool{}
	for _, f := range geo.Fields {
		maps[f.Map] = true
	}
	if m, n, _ := strings.Cut(s.Theatre, "|"); s.Theatre != "" && geo.FieldNamed(m, n) == nil {
		s.Theatre = ""
	}
	if s.Lang != "en" && s.Lang != "fr" {
		s.Lang = ""
	}
	if s.SrsAddr != "" {
		h, p, err := net.SplitHostPort(s.SrsAddr)
		if n := 0; err != nil || h == "" || len(s.SrsAddr) > 120 || model.PlainName(s.SrsAddr, 120) != s.SrsAddr || strings.ContainsAny(h, "/ @?#") {
			s.SrsAddr = ""
		} else if _, err := fmt.Sscan(p, &n); err != nil || n < 1 || n > 65535 {
			s.SrsAddr = ""
		}
	}
	real := map[string]bool{}
	for _, r := range realNames {
		if v, ok := s.Real[r.key]; ok {
			real[r.key] = v
		}
	}
	if s.Real = real; len(real) == 0 {
		s.Real = nil
	}
	if s.Auth != nil {
		n, err := s.Auth.Normal()
		if err != nil {
			s.Auth = nil
		} else {
			s.Auth = &n
		}
	}
	if r := s.Raid; r != nil {
		r.Name = model.PlainName(r.Name, 24)
		if d := time.Until(r.TOT); !maps[r.Map] || !cockpit.OnGlobe(r.Lat, r.Lon) || d < 3*time.Minute || d > 6*time.Hour {
			s.Raid = nil
		}
	}
	text := func(t string) string {
		if len(t) > shareText || strings.ContainsRune(t, 0) {
			return ""
		}
		return t
	}
	if s.Checks = text(s.Checks); len(radio.ParseChecks(s.Checks)) == 0 {
		s.Checks = ""
	}
	if s.Procedure = text(s.Procedure); len(nlu.ParseLocal(s.Procedure)) == 0 {
		s.Procedure = ""
	}
	return s, nil
}

// shareApply applies the selected parts of a received file. Replaced files are
// kept with the .bak suffix.
func (a *App) shareApply(s shareFile) (notes []string, err error) {
	back := func(n string) error {
		p := filepath.Join(a.Dir, n)
		b, err := os.ReadFile(p)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		return store.ReplaceFile(p+".bak", b)
	}
	a.Mu.Lock()
	a.Save()
	a.Mu.Unlock()
	if err := back("config.json"); err != nil {
		return nil, errors.New("impossible de garder une copie de tes réglages : rien n'a changé")
	}
	write := func(n, text string) error {
		if text == "" {
			return nil
		}
		if err := back(n); err != nil {
			return err
		}
		return store.ReplaceFile(filepath.Join(a.Dir, n), []byte(text))
	}
	if err := write("checklists.txt", s.Checks); err != nil {
		return nil, err
	}
	if err := write("procedures.txt", s.Procedure); err != nil {
		return nil, err
	}
	if s.Checks != "" {
		a.Mu.Lock()
		a.Crew.Duty.Lists = nil
		a.Mu.Unlock()
	}
	if s.Procedure != "" {
		notes = append(notes, "Les procédures locales seront lues au prochain lancement d'Ogma.")
	}
	c := map[string]any{}
	if s.Theatre != "" {
		c["field"] = s.Theatre
	}
	if s.Lang != "" {
		c["lang"] = s.Lang
	}
	if s.SrsAddr != "" {
		c["srsAddr"], c["srsManual"] = s.SrsAddr, true
	}
	for k, v := range s.Real {
		c[k] = v
	}
	if len(c) > 0 {
		b, _ := json.Marshal(map[string]any{"cmd": "config", "config": c})
		if err := a.command(b); err != nil {
			return nil, err
		}
	}
	a.Mu.Lock()
	defer a.Mu.Unlock()
	if s.Auth != nil {
		n := *s.Auth
		n.On = a.Cfg.Auth.On // each player chooses whether to be challenged
		if err := a.Codes.SetAuth(n); err != nil {
			return nil, err
		}
	}
	if r := s.Raid; r != nil {
		if r.Map != a.E.F.Map {
			notes = append(notes, "Le raid est sur une autre carte ("+r.Map+") : importe-le une fois dans la mission.")
		} else {
			a.E.Air.Raid = &desk.Raid{Map: r.Map, Name: r.Name, Lat: r.Lat, Lon: r.Lon, TOT: a.E.Now().Add(time.Until(r.TOT))}
		}
	}
	return notes, nil
}
