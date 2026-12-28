package main

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Chaque langue a le même nombre de lignes, les mêmes valeurs et les mêmes balises.
func TestI18nFiles(t *testing.T) {
	fr := i18nLines("fr")
	vals, tags := regexp.MustCompile(`%\.?\d*[sdvcf]`), regexp.MustCompile(`<[^>]*>|href="[^"]*"`)
	seen := map[string]bool{}
	for _, s := range fr {
		if seen[s] || s == "" {
			t.Errorf("texte vide ou en double : %q", s)
		}
		seen[s] = true
	}
	for _, l := range uiLangs[1:] {
		x := i18nLines(l)
		if len(x) != len(fr) {
			t.Fatalf("%s : %d lignes au lieu de %d", l, len(x), len(fr))
		}
		for i := range x {
			if x[i] == "" || len(vals.FindAllString(x[i], -1)) != len(vals.FindAllString(fr[i], -1)) {
				t.Errorf("%s, ligne %d : %q pour %q", l, i+1, x[i], fr[i])
			}
			a, b := tags.FindAllString(fr[i], -1), tags.FindAllString(x[i], -1)
			slices.Sort(a)
			slices.Sort(b)
			if !slices.Equal(a, b) {
				t.Errorf("%s, ligne %d : balises %v pour %v", l, i+1, b, a)
			}
		}
	}
}

func TestI18nPages(t *testing.T) {
	for n, b := range map[string][]byte{"ui": uiHTML, "guide": guideHTML, "radios": radiosHTML, "codes": authHTML, "calibrage": calibHTML, "controle": controlHTML, "debrief": debriefHTML, "rejeu": replayHTML, "plan": planHTML, "partage": shareHTML, "phone": phoneHTML} {
		if string(localize(b, "fr", "Magic", false)) != string(b) {
			t.Errorf("%s : la page française change", n)
		}
		s := string(localize(b, "de", "", false))
		if !strings.Contains(s, `lang="de"`) || strings.Count(s, "OG.page()") != 1 || strings.Index(s, "i18n.js") > strings.Index(s, "OG.page()") {
			t.Errorf("%s : script de langue mal placé", n)
		}
	}
	s := string(localize(planHTML, "es", "", true))
	if strings.Contains(s, "src=\"i18n.js") || !strings.Contains(s, "Copiar el código") {
		t.Error("le formulaire isolé doit contenir ses traductions")
	}
	if len(s) > 80000 {
		t.Errorf("formulaire isolé trop lourd : %d", len(s))
	}
}

func TestI18nText(t *testing.T) {
	for in, want := range map[string]string{"fr-FR": "fr", "de_AT": "de", "zh-Hans-CN": "zh", "es": "es", "it-IT": "en", "": "en"} {
		if got := pickLang(in); got != want {
			t.Errorf("%q : %s au lieu de %s", in, got, want)
		}
	}
	for _, c := range [][3]string{{"en", "Quitter Ogma", "Quit Ogma"}, {"fr", "Quitter Ogma", "Quitter Ogma"}, {"de", "Non reçu : personne", "Nicht empfangen: niemand"}, {"en", "texte jamais vu", "texte jamais vu"}} {
		if got := trText(c[0], c[1]); got != c[2] {
			t.Errorf("%s, %q : %q au lieu de %q", c[0], c[1], got, c[2])
		}
	}
}
