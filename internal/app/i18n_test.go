package app

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"ogma/assets"
	"ogma/internal/adapter/desktop"
	"ogma/internal/app/core"
)

// Every language has the same number of lines, the same values and the same tags.
func TestI18nFiles(t *testing.T) {
	fr := core.I18nLines("fr")
	vals, tags := regexp.MustCompile(`%\.?\d*[sdvcf]`), regexp.MustCompile(`<[^>]*>|href="[^"]*"`)
	seen := map[string]bool{}
	for _, s := range fr {
		if seen[s] || s == "" {
			t.Errorf("empty or duplicate text: %q", s)
		}
		seen[s] = true
	}
	for _, l := range core.UiLangs[1:] {
		x := core.I18nLines(l)
		if len(x) != len(fr) {
			t.Fatalf("%s: %d lines instead of %d", l, len(x), len(fr))
		}
		for i := range x {
			if x[i] == "" || len(vals.FindAllString(x[i], -1)) != len(vals.FindAllString(fr[i], -1)) {
				t.Errorf("%s, line %d: %q for %q", l, i+1, x[i], fr[i])
			}
			a, b := tags.FindAllString(fr[i], -1), tags.FindAllString(x[i], -1)
			slices.Sort(a)
			slices.Sort(b)
			if !slices.Equal(a, b) {
				t.Errorf("%s, line %d: tags %v for %v", l, i+1, b, a)
			}
		}
	}
}

func TestI18nPages(t *testing.T) {
	for n, b := range map[string][]byte{"ui": assets.UI, "guide": assets.Guide, "radios": assets.Radios, "codes": assets.Codes, "calibrage": assets.Calibration, "controle": assets.Control, "debrief": assets.Debrief, "rejeu": assets.Replay, "plan": assets.Plan, "partage": assets.Share, "phone": assets.Phone, "zones": assets.AirspacesPage} {
		if string(core.Localize(b, "fr", "Magic", false)) != string(b) {
			t.Errorf("%s: the French page changes", n)
		}
		s := string(core.Localize(b, "de", "", false))
		if !strings.Contains(s, `lang="de"`) || strings.Count(s, "OG.page()") != 1 || strings.Index(s, "i18n.js") > strings.Index(s, "OG.page()") {
			t.Errorf("%s: language script misplaced", n)
		}
	}
	s := string(core.Localize(assets.Plan, "es", "", true))
	if strings.Contains(s, "src=\"i18n.js") || !strings.Contains(s, "Copiar el código") {
		t.Error("the standalone form must contain its translations")
	}
	if len(s) > 80000 {
		t.Errorf("standalone form too large: %d", len(s))
	}
}

// A new install starts in English; an existing one keeps the language it had.
func TestDefaultLanguage(t *testing.T) {
	t.Setenv("OGMA_LANG", "de-DE")
	if a := newApp(t.TempDir()); a.UiLang() != "en" {
		t.Error("new install:", a.UiLang())
	}
	for cfg, want := range map[string]string{`{}`: core.PickLang(desktop.SysLang()), `{"ui":""}`: core.PickLang(desktop.SysLang()), `{"ui":"es"}`: "es"} {
		d := t.TempDir()
		os.WriteFile(filepath.Join(d, "config.json"), []byte(cfg), 0o644)
		if a := newApp(d); a.UiLang() != want {
			t.Errorf("%s: %s instead of %s", cfg, a.UiLang(), want)
		}
	}
}

func TestI18nText(t *testing.T) {
	for in, want := range map[string]string{"fr-FR": "fr", "de_AT": "de", "zh-Hans-CN": "zh", "es": "es", "it-IT": "en", "": "en"} {
		if got := core.PickLang(in); got != want {
			t.Errorf("%q: %s instead of %s", in, got, want)
		}
	}
	for _, c := range [][3]string{{"en", "Quitter Ogma", "Quit Ogma"}, {"fr", "Quitter Ogma", "Quitter Ogma"}, {"de", "Non reçu : personne", "Nicht empfangen: niemand"}, {"en", "texte jamais vu", "texte jamais vu"}} {
		if got := core.TrText(c[0], c[1]); got != c[2] {
			t.Errorf("%s, %q: %q instead of %q", c[0], c[1], got, c[2])
		}
	}
}
