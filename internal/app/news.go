package app

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"ogma/assets"
	"ogma/internal/adapter/desktop"
	"ogma/internal/adapter/online"
	"ogma/internal/adapter/store"
)

// After an update, the window opens once on the news. It comes from the changelog
// shipped with the program: nothing is fetched online.

var changelog string // given to Main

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

func (a *App) seenFile() string { return store.DataPath(a.dir, "seen-version.txt") }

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
	a.seen = online.Version
	if err := os.WriteFile(a.seenFile(), []byte(online.Version+"\n"), 0o644); err != nil {
		log.Print("news: ", err)
	}
}

// news returns the news since the last version seen, at least that of the current
// version; show tells whether to display it unprompted (lock held).
func (a *App) news() map[string]any {
	list := []newsVersion{}
	for _, n := range readNews(changelog) {
		if n.Version == online.Version || a.seen != "" && online.Newer(n.Version, a.seen) && !online.Newer(n.Version, online.Version) {
			list = append(list, n)
		}
	}
	return map[string]any{"version": online.Version, "from": a.seen, "show": a.seen == "" || online.Newer(online.Version, a.seen), "list": list}
}

var (
	titleTag = regexp.MustCompile(`<title>[^<]*</title>`)
	nameTag  = regexp.MustCompile(`<h1>Ogma</h1>`)
)

// windowPage is the main page, with the version in its title and name.
func windowPage() []byte {
	b := titleTag.ReplaceAll(assets.UI, []byte("<title>"+desktop.WinTitle()+"</title>"))
	return bytes.Replace(b, nameTag.Find(b), []byte(`<h1>Ogma <small id="ver">`+online.Version+`</small></h1>`), 1)
}
