package app

import (
	"strings"

	"ogma/internal/app/cockpit"
	"ogma/internal/app/radio"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
)

type shareFile struct {
	Ogma      string          `json:"ogma"`
	Version   string          `json:"version"`
	Theatre   string          `json:"theatre,omitempty"` // selected airfield, "Map|Airfield"
	Lang      string          `json:"lang,omitempty"`
	SrsAddr   string          `json:"srsAddr,omitempty"`
	Real      map[string]bool `json:"realisme,omitempty"`
	Auth      *model.Auth     `json:"codes,omitempty"`
	Raid      *shareRaid      `json:"raid,omitempty"`
	Zones     []*geo.Sector   `json:"espaces,omitempty"`
	Checks    string          `json:"checklists,omitempty"`
	Procedure string          `json:"procedures,omitempty"`
}

// keep keeps only the selected parts.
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
	if parts["codes"] {
		o.Auth = s.Auth
	}
	if parts["raid"] {
		o.Raid = s.Raid
	}
	if parts["espaces"] {
		o.Zones = s.Zones
	}
	if parts["checklists"] {
		o.Checks = s.Checks
	}
	if parts["procedures"] {
		o.Procedure = s.Procedure
	}
	return o
}

// clean erases what is not valid in a received file.
func (s *shareFile) clean() {
	s.Version = model.PlainName(s.Version, 16)
	if m, n, _ := strings.Cut(s.Theatre, "|"); s.Theatre != "" && geo.FieldNamed(m, n) == nil {
		s.Theatre = ""
	}
	if s.Lang != "en" && s.Lang != "fr" {
		s.Lang = ""
	}
	if s.SrsAddr != "" && !validAddr(s.SrsAddr) {
		s.SrsAddr = ""
	}
	s.dropUnknown()
	s.dropCodes()
	if r := s.Raid; r != nil {
		r.Name = model.PlainName(r.Name, 24)
		if !validRaid(r) {
			s.Raid = nil
		}
	}
	s.Zones = cockpit.ValidSectors(s.Zones)
	s.dropTexts()
}

// dropUnknown keeps only the known realism settings.
func (s *shareFile) dropUnknown() {
	real := map[string]bool{}
	for _, r := range realNames {
		if v, ok := s.Real[r.key]; ok {
			real[r.key] = v
		}
	}
	if s.Real = real; len(real) == 0 {
		s.Real = nil
	}
}

// dropCodes writes the military codes in their usual form, or erases them.
func (s *shareFile) dropCodes() {
	if s.Auth == nil {
		return
	}
	n, err := s.Auth.Normal()
	if err != nil {
		s.Auth = nil
	} else {
		s.Auth = &n
	}
}

// dropTexts erases the checklists and procedures that are too long or that Ogma cannot read.
func (s *shareFile) dropTexts() {
	text := func(t string) string {
		if len(t) > shareText || strings.ContainsRune(t, 0) {
			return ""
		}
		return t
	}
	if s.Checks = text(s.Checks); len(radio.ParseChecks(s.Checks)) == 0 {
		s.Checks = ""
	}
	s.Procedure = text(s.Procedure)
	if l, _ := nlu.ParseLocal(s.Procedure); len(l) == 0 {
		s.Procedure = ""
	}
}

// parts describes the contents, for the page.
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
	if s.Auth != nil {
		add("codes", "Codes militaires", "Les codes sont lisibles dans le fichier.", "Table, mot RAMROD et mots de passe")
	}
	if s.Raid != nil {
		add("raid", "Raid", "", strings.TrimPrefix(s.Raid.Name+", ", ", ")+s.Raid.Map+", heure sur objectif "+s.Raid.TOT.Local().Format("15h04"))
	}
	if len(s.Zones) > 0 {
		var i []string
		for _, z := range s.Zones {
			i = append(i, z.Name+", "+z.Map)
		}
		add("espaces", "Zones de contrôle", "", i...)
	}
	if s.Checks != "" {
		var i []string
		for _, p := range radio.ParseChecks(s.Checks) {
			i = append(i, model.PlainName(strings.Join(p.Planes, ", "), 80))
		}
		add("checklists", "Checklists", "", i...)
	}
	if s.Procedure != "" {
		var i []string
		l, _ := nlu.ParseLocal(s.Procedure)
		for _, p := range l {
			i = append(i, model.PlainName(p.Field+", "+p.MapName, 80))
		}
		add("procedures", "Procédures locales", "", i...)
	}
	return l
}
