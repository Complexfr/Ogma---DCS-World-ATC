package app

import (
	"strings"

	"ogma/internal/app/radio"
	"ogma/internal/domain/atc/model"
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
	if parts["checklists"] {
		o.Checks = s.Checks
	}
	if parts["procedures"] {
		o.Procedure = s.Procedure
	}
	return o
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
	if s.Checks != "" {
		var i []string
		for _, p := range radio.ParseChecks(s.Checks) {
			i = append(i, model.PlainName(strings.Join(p.Planes, ", "), 80))
		}
		add("checklists", "Checklists", "", i...)
	}
	if s.Procedure != "" {
		var i []string
		for _, p := range nlu.ParseLocal(s.Procedure) {
			i = append(i, model.PlainName(p.Field+", "+p.MapName, 80))
		}
		add("procedures", "Procédures locales", "", i...)
	}
	return l
}
