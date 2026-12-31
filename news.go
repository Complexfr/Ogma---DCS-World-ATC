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

// After an update, the window opens once on the news. It comes from the changelog
// shipped with the program: nothing is fetched online.

//go:embed CHANGELOG.fr.md
var changelog string

// winTitle is the window title; tray_windows.go finds the window by it.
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

// readNews splits the changelog: "## version — date", one title per plain line,
// one item per dash.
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

func (a *App) seenFile() string { return dataPath(a.dir, "seen-version.txt") }

// loadSeen reads the last version whose news has been seen. A first install has
// nothing to announce.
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
		log.Print("news: ", err)
	}
}

// news returns the news since the last version seen, at least that of the current
// version; show tells whether to display it unprompted (lock held).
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

// windowPage is the main page, with the version in its title and name.
func windowPage() []byte {
	b := titleTag.ReplaceAll(uiHTML, []byte("<title>"+winTitle+"</title>"))
	return bytes.Replace(b, nameTag.Find(b), []byte(`<h1>Ogma <small id="ver">`+version+`</small></h1>`), 1)
}
