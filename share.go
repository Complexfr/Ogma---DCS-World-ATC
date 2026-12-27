package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Partage : les réglages communs à une escadrille dans un seul fichier. Rien de
// personnel n'y entre : ni indicatif, ni nom, ni touches, ni son, ni mot de passe.

//go:embed assets/share.html
var shareHTML []byte

const (
	shareTag  = "Ogma, réglages partagés"
	shareMax  = 1 << 19
	shareText = 1 << 17
	maxZones  = 40
)

type shareFile struct {
	Ogma      string          `json:"ogma"`
	Version   string          `json:"version"`
	Theatre   string          `json:"theatre,omitempty"` // terrain choisi, "Carte|Terrain"
	Lang      string          `json:"lang,omitempty"`
	SrsAddr   string          `json:"srsAddr,omitempty"`
	Real      map[string]bool `json:"realisme,omitempty"`
	Zones     []NoFly         `json:"zones,omitempty"`
	Auth      *Auth           `json:"codes,omitempty"`
	Raid      *shareRaid      `json:"raid,omitempty"`
	Checks    string          `json:"checklists,omitempty"`
	Procedure string          `json:"procedures,omitempty"`
}

type shareRaid struct {
	Map  string    `json:"map"`
	Name string    `json:"name"`
	Lat  float64   `json:"lat"`
	Lon  float64   `json:"lon"`
	TOT  time.Time `json:"tot"`
}

// Réglages de réalisme : ceux qui changent le jeu de tous, pas le confort de chacun.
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

// shareAll rassemble tout ce qui peut se partager.
func (a *App) shareAll() shareFile {
	a.mu.Lock()
	defer a.mu.Unlock()
	c := a.cfg
	s := shareFile{Ogma: shareTag, Version: version, Theatre: c.Field, Lang: c.Lang, SrsAddr: c.SrsAddr, Zones: c.Zones, Real: map[string]bool{}}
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
		s.SrsAddr = "" // ton propre PC : inutile aux autres
	}
	if n := c.Auth; n.Table != "" || n.Ramrod != "" || n.Sign != "" {
		s.Auth = &n
	}
	if r := a.e.Air.raid; r != nil && !r.over && r.TOT.After(a.e.Now()) {
		s.Raid = &shareRaid{r.Map, r.Name, r.Lat, r.Lon, r.TOT.UTC()}
	}
	read := func(n string) string {
		b, err := os.ReadFile(filepath.Join(a.dir, n))
		if err != nil || len(b) > shareText || !utf8.Valid(b) {
			return ""
		}
		return string(b)
	}
	s.Checks, s.Procedure = read("checklists.txt"), read("procedures.txt")
	return s
}

// keep ne garde que les parties choisies.
func (s shareFile) keep(parts map[string]bool) shareFile {
	o := shareFile{Ogma: s.Ogma, Version: s.Version}
	if parts["terrain"] {
		o.Theatre = s.Theatre
	}
	if parts["langue"] {
		o.Lang = s.Lang
	}
	if parts["srs"] {
		o.SrsAddr = s.SrsAddr
	}
	if parts["realisme"] {
		o.Real = s.Real
	}
	if parts["zones"] {
		o.Zones = s.Zones
	}
	if parts["codes"] {
		o.Auth = s.Auth
	}
	if parts["raid"] {
		o.Raid = s.Raid
	}
	if parts["checklists"] {
		o.Checks = s.Checks
	}
	if parts["procedures"] {
		o.Procedure = s.Procedure
	}
	return o
}

func plainName(s string, n int) string {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '<' || r == '>' || r == utf8.RuneError {
			return -1
		}
		return r
	}, s))
	if r := []rune(s); len(r) > n {
		s = string(r[:n])
	}
	return s
}

func onGlobe(lat, lon float64) bool {
	return math.Abs(lat) <= 90 && math.Abs(lon) <= 180 && lat == lat && lon == lon
}

// readShare lit un fichier reçu et écarte ce qui n'est pas valable.
func readShare(b []byte) (s shareFile, err error) {
	if len(b) > shareMax {
		return s, errors.New("ce fichier est trop gros")
	}
	b = []byte(strings.TrimPrefix(string(b), "\ufeff"))
	if json.Unmarshal(b, &s) != nil || s.Ogma != shareTag {
		return shareFile{}, errors.New("ce n'est pas un fichier de réglages Ogma")
	}
	s.Version = plainName(s.Version, 16)
	maps := map[string]bool{}
	for _, f := range fields {
		maps[f.Map] = true
	}
	if m, n, _ := strings.Cut(s.Theatre, "|"); s.Theatre != "" && fieldNamed(m, n) == nil {
		s.Theatre = ""
	}
	if s.Lang != "en" && s.Lang != "fr" {
		s.Lang = ""
	}
	if s.SrsAddr != "" {
		h, p, err := net.SplitHostPort(s.SrsAddr)
		if n := 0; err != nil || h == "" || len(s.SrsAddr) > 120 || plainName(s.SrsAddr, 120) != s.SrsAddr || strings.ContainsAny(h, "/ @?#") {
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
	var z []NoFly
	for _, x := range s.Zones {
		x.Name = plainName(x.Name, 24)
		if maps[x.Map] && x.Name != "" && onGlobe(x.Lat, x.Lon) && x.Radius >= 0.5 && x.Radius <= 100 && x.Top >= 0 && x.Top <= 100000 && len(z) < maxZones {
			z = append(z, x)
		}
	}
	s.Zones = z
	if s.Auth != nil {
		n, err := s.Auth.normal()
		if err != nil {
			s.Auth = nil
		} else {
			s.Auth = &n
		}
	}
	if r := s.Raid; r != nil {
		r.Name = plainName(r.Name, 24)
		if d := time.Until(r.TOT); !maps[r.Map] || !onGlobe(r.Lat, r.Lon) || d < 3*time.Minute || d > 6*time.Hour {
			s.Raid = nil
		}
	}
	text := func(t string) string {
		if len(t) > shareText || strings.ContainsRune(t, 0) {
			return ""
		}
		return t
	}
	if s.Checks = text(s.Checks); len(parseChecks(s.Checks)) == 0 {
		s.Checks = ""
	}
	if s.Procedure = text(s.Procedure); len(parseLocal(s.Procedure)) == 0 {
		s.Procedure = ""
	}
	return s, nil
}

// parts décrit le contenu, pour la page.
func (s shareFile) parts() []sharePart {
	l := []sharePart{}
	add := func(k, n string, w string, info ...string) { l = append(l, sharePart{k, n, info, w}) }
	if s.Theatre != "" {
		add("terrain", "Terrain", "", strings.ReplaceAll(s.Theatre, "|", ", "))
	}
	if s.Lang != "" {
		add("langue", "Langue de l'ATC", "", map[string]string{"en": "Anglais", "fr": "Français"}[s.Lang])
	}
	if s.SrsAddr != "" {
		add("srs", "Adresse du serveur SRS", "Ogma s'y connectera en mode Partagé. Accepte seulement une adresse que tu connais.", s.SrsAddr)
	}
	if len(s.Real) > 0 {
		var i []string
		for _, r := range realNames {
			if v, ok := s.Real[r.key]; ok {
				i = append(i, r.name+" : "+map[bool]string{true: "oui", false: "non"}[v])
			}
		}
		add("realisme", "Réalisme", "", i...)
	}
	if len(s.Zones) > 0 {
		var i []string
		for _, z := range s.Zones {
			i = append(i, fmt.Sprintf("%s, %s, %s NM", z.Name, z.Map, strings.TrimSuffix(comma(z.Radius), ",0")))
		}
		add("zones", "Zones et champs de tir", "", i...)
	}
	if s.Auth != nil {
		add("codes", "Codes militaires", "Les codes sont lisibles dans le fichier.", "Table, mot RAMROD et mots de passe")
	}
	if s.Raid != nil {
		add("raid", "Raid", "", strings.TrimPrefix(s.Raid.Name+", ", ", ")+s.Raid.Map+", heure sur objectif "+s.Raid.TOT.Local().Format("15h04"))
	}
	if s.Checks != "" {
		var i []string
		for _, p := range parseChecks(s.Checks) {
			i = append(i, plainName(strings.Join(p.planes, ", "), 80))
		}
		add("checklists", "Checklists", "", i...)
	}
	if s.Procedure != "" {
		var i []string
		for _, p := range parseLocal(s.Procedure) {
			i = append(i, plainName(p.field+", "+p.mapName, 80))
		}
		add("procedures", "Procédures locales", "", i...)
	}
	return l
}

// shareApply met en place les parties choisies d'un fichier reçu. Les fichiers
// remplacés sont gardés avec le suffixe .bak.
func (a *App) shareApply(s shareFile) (notes []string, err error) {
	back := func(n string) error {
		p := filepath.Join(a.dir, n)
		b, err := os.ReadFile(p)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		return replaceFile(p+".bak", b)
	}
	a.mu.Lock()
	a.save()
	zones := append([]NoFly{}, a.cfg.Zones...)
	a.mu.Unlock()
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
		return replaceFile(filepath.Join(a.dir, n), []byte(text))
	}
	if err := write("checklists.txt", s.Checks); err != nil {
		return nil, err
	}
	if err := write("procedures.txt", s.Procedure); err != nil {
		return nil, err
	}
	if s.Checks != "" {
		a.mu.Lock()
		a.crew.lists = nil
		a.mu.Unlock()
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
	if len(s.Zones) > 0 { // même nom sur la même carte : remplacée ; sinon ajoutée
		left := 0
		for _, n := range s.Zones {
			found := false
			for i, z := range zones {
				if z.Map == n.Map && strings.EqualFold(z.Name, n.Name) {
					zones[i], found = n, true
					break
				}
			}
			if !found && len(zones) < maxZones {
				zones = append(zones, n)
			} else if !found {
				left++
			}
		}
		if left > 0 {
			notes = append(notes, fmt.Sprintf("%d zones laissées de côté : %d au maximum.", left, maxZones))
		}
		c["zones"] = zones
	}
	if len(c) > 0 {
		b, _ := json.Marshal(map[string]any{"cmd": "config", "config": c})
		if err := a.command(b); err != nil {
			return nil, err
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if s.Auth != nil {
		n := *s.Auth
		n.On = a.cfg.Auth.On // chacun choisit s'il veut être interrogé
		if err := a.setAuth(n); err != nil {
			return nil, err
		}
	}
	if r := s.Raid; r != nil {
		if r.Map != a.e.F.Map {
			notes = append(notes, "Le raid est sur une autre carte ("+r.Map+") : importe-le une fois dans la mission.")
		} else {
			a.e.Air.raid = &Raid{Map: r.Map, Name: r.Name, Lat: r.Lat, Lon: r.Lon, TOT: a.e.Now().Add(time.Until(r.TOT))}
		}
	}
	return notes, nil
}
