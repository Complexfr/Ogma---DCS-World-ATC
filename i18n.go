package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
)

// Langue de la fenêtre, du guide et des notifications. Tout le programme est
// écrit en français ; assets/i18n/fr.txt liste les textes, un par ligne, et les
// autres fichiers donnent la traduction à la même ligne. « %s » tient la place
// d'une valeur. La langue de l'ATC est un autre réglage (Config.Lang).

//go:embed assets/i18n/*.txt
var i18nFS embed.FS

//go:embed assets/i18n.js
var i18nJS string

// uiLangs : langues de la fenêtre, dans l'ordre de la liste.
var uiLangs = []string{"fr", "en", "de", "es", "zh"}

func i18nLines(lang string) []string {
	b, _ := i18nFS.ReadFile("assets/i18n/" + lang + ".txt")
	return strings.Split(strings.TrimRight(strings.ReplaceAll(string(b), "\r", ""), "\n"), "\n")
}

var i18nPairs = sync.OnceValue(func() map[string][][2]string {
	fr, m := i18nLines("fr"), map[string][][2]string{}
	for _, l := range uiLangs[1:] {
		for i, t := range i18nLines(l) {
			m[l] = append(m[l], [2]string{fr[i], t})
		}
	}
	return m
})

// pickLang ramène une langue de Windows (« de-CH ») à l'une des cinq, sinon l'anglais.
func pickLang(s string) string {
	l, _, _ := strings.Cut(strings.ToLower(strings.ReplaceAll(s, "_", "-")), "-")
	if slices.Contains(uiLangs, l) {
		return l
	}
	return "en"
}

// uiLang : la langue choisie, sinon celle de Windows (verrou tenu).
func (a *App) uiLang() string {
	if slices.Contains(uiLangs, a.cfg.UI) {
		return a.cfg.UI
	}
	return pickLang(sysLang())
}

// tr traduit un texte affiché hors des pages : notifications, sous-titres.
func (a *App) tr(s string) string { return trText(a.uiLang(), s) }

func trText(lang, s string) string {
	pairs := i18nPairs()[lang]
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
		best, out = len(p[0]), strings.Replace(p[1], "%s", trText(lang, s[len(lit[0]):len(s)-len(lit[1])]), 1)
	}
	return out
}

var (
	bodyScript = regexp.MustCompile(`(?s)(<body.*?)<script>`)
	htmlLang   = []byte(`<html lang="fr">`)
)

// i18nScript donne le script et sa table. Pour une page isolée, page ne garde
// que les textes qu'elle contient.
func i18nScript(lang string, page []byte) []byte {
	t := i18nPairs()[lang]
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
	b, _ := json.Marshal(t) // échappe « < » : aucun texte ne peut fermer la balise script
	return []byte("window.OG={l:" + `"` + lang + `"` + ",t:" + string(b) + "};\n" + i18nJS)
}

// localize prépare une page dans la langue voulue. Le script est chargé à part,
// ou écrit dans la page quand elle doit s'ouvrir sans Ogma (alone).
func localize(b []byte, lang, awacs string, alone bool) []byte {
	if lang == "fr" {
		return b
	}
	run := "OG.page()"
	if awacs != "" {
		n, _ := json.Marshal(awacs)
		run = "OG.awacs=" + string(n) + ";" + run
	}
	src := []byte(`<script src="i18n.js?` + lang + `-` + version + `"></script>`)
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

func (a *App) serveI18n(w http.ResponseWriter, r *http.Request) {
	l, _, _ := strings.Cut(r.URL.RawQuery, "-")
	if !slices.Contains(uiLangs[1:], l) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Write(i18nScript(l, nil))
}

// inUI écrit une page dans la langue de la fenêtre.
func (a *App) inUI(w http.ResponseWriter, b []byte, awacs string, alone bool) {
	a.mu.Lock()
	l := a.uiLang()
	a.mu.Unlock()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(localize(b, l, awacs, alone))
}
