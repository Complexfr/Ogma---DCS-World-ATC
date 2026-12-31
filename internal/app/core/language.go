package core

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"ogma/assets"
	"ogma/internal/adapter/desktop"
	"ogma/internal/adapter/online"
	"ogma/internal/adapter/store"
)

// Language translates the texts of the window.
type Language struct {
	*State

	seen string // last version whose news were seen
}

// Language of the window, the guide and the notifications, English by default. The
// source texts are in French: assets/i18n/fr.txt lists them, one per line, and the
// other files give the translation on the same line. "%s" stands for a value. The
// ATC language is a separate setting (Config.Lang).

// UiLangs: window languages, in list order.
var UiLangs = []string{"fr", "en", "de", "es", "zh"}

func I18nLines(lang string) []string {
	b, _ := assets.I18n.ReadFile("i18n/" + lang + ".txt")
	return strings.Split(strings.TrimRight(strings.ReplaceAll(string(b), "\r", ""), "\n"), "\n")
}

var I18nPairs = sync.OnceValue(func() map[string][][2]string {
	fr, m := I18nLines("fr"), map[string][][2]string{}
	for _, l := range UiLangs[1:] {
		for i, t := range I18nLines(l) {
			m[l] = append(m[l], [2]string{fr[i], t})
		}
	}
	return m
})

// PickLang maps a Windows language ("de-CH") to one of the five, or else English.
func PickLang(s string) string {
	l, _, _ := strings.Cut(strings.ToLower(strings.ReplaceAll(s, "_", "-")), "-")
	if slices.Contains(UiLangs, l) {
		return l
	}
	return "en"
}

// UiLang: the chosen language, or else the Windows one (lock held).
func (a *Language) UiLang() string {
	if slices.Contains(UiLangs, a.Cfg.UI) {
		return a.Cfg.UI
	}
	return PickLang(desktop.SysLang())
}

// Tr translates a text shown outside the pages: notifications, subtitles.
func (a *Language) Tr(s string) string { return TrText(a.UiLang(), s) }

func TrText(lang, s string) string {
	pairs := I18nPairs()[lang]
	for _, p := range pairs {
		if p[0] == s {
			return p[1]
		}
	}
	best, out := 0, s
	for _, p := range pairs {
		lit := strings.Split(p[0], "%s")
		if n := len(p[0]); len(lit) != 2 || n <= best || len(s) <= n-2 || !strings.HasPrefix(s, lit[0]) || !strings.HasSuffix(s, lit[1]) {
			continue
		}
		best, out = len(p[0]), strings.Replace(p[1], "%s", TrText(lang, s[len(lit[0]):len(s)-len(lit[1])]), 1)
	}
	return out
}

var (
	bodyScript = regexp.MustCompile(`(?s)(<body.*?)<script>`)
	htmlLang   = []byte(`<html lang="fr">`)
)

// i18nScript returns the script and its table. For a standalone page, page keeps
// only the texts it contains.
func i18nScript(lang string, page []byte) []byte {
	t := I18nPairs()[lang]
	if page != nil {
		all := regexp.MustCompile(`\s+`).ReplaceAllString(strings.ReplaceAll(string(page), `\'`, "'"), " ")
		t = slices.DeleteFunc(slices.Clone(t), func(p [2]string) bool {
			for _, x := range regexp.MustCompile(`%\.?\d*[sdvcf]`).Split(p[0], -1) {
				if !strings.Contains(all, strings.TrimSpace(x)) {
					return true
				}
			}
			return false
		})
	}
	b, _ := json.Marshal(t) // escapes "<": no text can close the script tag
	return []byte("window.OG={l:" + `"` + lang + `"` + ",t:" + string(b) + "};\n" + assets.I18nJS)
}

// Localize prepares a page in the given language. The script is loaded separately,
// or written into the page when it must open without Ogma (alone).
func Localize(b []byte, lang, awacs string, alone bool) []byte {
	if lang == "fr" {
		return b
	}
	run := "OG.page()"
	if awacs != "" {
		n, _ := json.Marshal(awacs)
		run = "OG.awacs=" + string(n) + ";" + run
	}
	src := []byte(`<script src="i18n.js?` + lang + `-` + online.Version + `"></script>`)
	if alone {
		src = append(append([]byte("<script>"), i18nScript(lang, b)...), "</script>"...)
	}
	b = bytes.Replace(b, htmlLang, []byte(`<html lang="`+lang+`">`), 1)
	m := bodyScript.FindSubmatchIndex(b)
	if m == nil {
		return b
	}
	return slices.Concat(b[:m[3]], src, []byte("<script>"+run+"</script>"), b[m[3]:])
}

func (a *Language) ServeI18n(w http.ResponseWriter, r *http.Request) {
	l, _, _ := strings.Cut(r.URL.RawQuery, "-")
	if !slices.Contains(UiLangs[1:], l) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Write(i18nScript(l, nil))
}

// InUI writes a page in the window language.
func (a *Language) InUI(w http.ResponseWriter, b []byte, awacs string, alone bool) {
	a.Mu.Lock()
	l := a.UiLang()
	a.Mu.Unlock()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(Localize(b, l, awacs, alone))
}

// After an update, the window opens once on the news. It comes from the changelog
// shipped with the program: nothing is fetched online.

var Changelog string // given to Main

type newsPart struct {
	Title string   `json:"title"`
	Items []string `json:"items"`
}

type NewsVersion struct {
	Version string     `json:"version"`
	Date    string     `json:"date"`
	Parts   []newsPart `json:"parts"`
}

// ReadNews splits the changelog: "## version — date", one title per plain line,
// one item per dash.
func ReadNews(s string) []NewsVersion {
	var out []NewsVersion
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimRight(l, " \r")
		if h, ok := strings.CutPrefix(l, "## "); ok {
			v, d, _ := strings.Cut(h, " — ")
			out = append(out, NewsVersion{Version: strings.TrimSpace(v), Date: d})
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

func (a *Language) SeenFile() string { return store.DataPath(a.Dir, "seen-version.txt") }

// LoadSeen reads the last version whose news has been seen. A first install has
// nothing to announce.
func (a *Language) LoadSeen() {
	if b, err := os.ReadFile(a.SeenFile()); err == nil {
		a.seen = strings.TrimSpace(string(b))
		return
	}
	if _, err := os.Stat(filepath.Join(a.Dir, "config.json")); err != nil {
		a.MarkSeen()
	}
}

func (a *Language) MarkSeen() {
	a.seen = online.Version
	if err := os.WriteFile(a.SeenFile(), []byte(online.Version+"\n"), 0o644); err != nil {
		log.Print("news: ", err)
	}
}

// News returns the news since the last version seen, at least that of the current
// version; show tells whether to display it unprompted (lock held).
func (a *Language) News() map[string]any {
	list := []NewsVersion{}
	for _, n := range ReadNews(Changelog) {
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

// WindowPage is the main page, with the version in its title and name.
func WindowPage() []byte {
	b := titleTag.ReplaceAll(assets.UI, []byte("<title>"+desktop.WinTitle()+"</title>"))
	return bytes.Replace(b, nameTag.Find(b), []byte(`<h1>Ogma <small id="ver">`+online.Version+`</small></h1>`), 1)
}
