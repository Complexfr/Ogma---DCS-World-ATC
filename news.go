package main

import (
	"bytes"
	_ "embed"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Après une mise à jour, la fenêtre s'ouvre une fois sur les nouveautés. Elles
// viennent du journal livré avec le programme : rien n'est cherché en ligne.

//go:embed CHANGELOG.md
var changelog string

// winTitle est le titre de la fenêtre ; tray_windows.go la retrouve par lui.
const winTitle = "Ogma " + version

type newsPart struct {
	Title string   `json:"title"`
	Items []string `json:"items"`
}

type newsVersion struct {
	Version string     `json:"version"`
	Date    string     `json:"date"`
	Parts   []newsPart `json:"parts"`
}

// readNews découpe le journal : « ## version — date », un titre par ligne
// simple, un point par tiret.
func readNews(s string) []newsVersion {
	var out []newsVersion
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimRight(l, " \r")
		if h, ok := strings.CutPrefix(l, "## "); ok {
			v, d, _ := strings.Cut(h, " — ")
			out = append(out, newsVersion{Version: strings.TrimSpace(v), Date: d})
			continue
		}
		if l == "" || strings.HasPrefix(l, "# ") || len(out) == 0 {
			continue
		}
		n := &out[len(out)-1]
		if t, ok := strings.CutPrefix(l, "- "); ok {
			if len(n.Parts) == 0 {
				n.Parts = append(n.Parts, newsPart{})
			}
			p := &n.Parts[len(n.Parts)-1]
			p.Items = append(p.Items, t)
		} else {
			n.Parts = append(n.Parts, newsPart{Title: l})
		}
	}
	return out
}

func (a *App) seenFile() string { return filepath.Join(a.dir, "version-vue.txt") }

// loadSeen lit la dernière version dont les nouveautés ont été vues. Une
// première installation n'a rien à annoncer.
func (a *App) loadSeen() {
	if b, err := os.ReadFile(a.seenFile()); err == nil {
		a.seen = strings.TrimSpace(string(b))
		return
	}
	if _, err := os.Stat(filepath.Join(a.dir, "config.json")); err != nil {
		a.markSeen()
	}
}

func (a *App) markSeen() {
	a.seen = version
	if err := os.WriteFile(a.seenFile(), []byte(version+"\n"), 0o644); err != nil {
		log.Print("nouveautés : ", err)
	}
}

// news donne les nouveautés depuis la dernière version vue, au moins celles de
// la version en cours ; show dit s'il faut les montrer d'office (verrou tenu).
func (a *App) news() map[string]any {
	list := []newsVersion{}
	for _, n := range readNews(changelog) {
		if n.Version == version || a.seen != "" && newer(n.Version, a.seen) && !newer(n.Version, version) {
			list = append(list, n)
		}
	}
	return map[string]any{"version": version, "from": a.seen, "show": a.seen == "" || newer(version, a.seen), "list": list}
}

var (
	titleTag = regexp.MustCompile(`<title>[^<]*</title>`)
	nameTag  = regexp.MustCompile(`<h1>Ogma</h1>`)
)

// windowPage est la page principale, avec la version dans son titre et son nom.
func windowPage() []byte {
	b := titleTag.ReplaceAll(uiHTML, []byte("<title>"+winTitle+"</title>"))
	return bytes.Replace(b, nameTag.Find(b), []byte(`<h1>Ogma <small id="ver">`+version+`</small></h1>`), 1)
}
