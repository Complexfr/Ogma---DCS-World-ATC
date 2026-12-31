package app

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"sync"

	"ogma/internal/domain/analysis"
)

// The report is in English, whatever the language of the window. Ogma writes its own
// messages in French, the language of the translation keys. What a player said or typed
// is never changed.

type enPattern struct {
	re *regexp.Regexp
	to string
	n  int // length of the fixed text
}

var reVerb = regexp.MustCompile(`%\.?\d*[sdvcf]`)

// enPatterns are the translations with values, the most precise first.
var enPatterns = sync.OnceValue(func() (l []enPattern) {
	pairs := slices.Clone(i18nPairs()["en"])
	for _, s := range []string{"Décollage de", "Missile : touché, venu de"} { // the page adds the value itself
		pairs = append(pairs, [2]string{s + " %s.", trText("en", s) + " %s."})
	}
	for _, p := range pairs {
		lit := reVerb.Split(p[0], -1)
		if len(lit) < 2 || len(strings.Join(lit, "")) < 4 {
			continue
		}
		for i := range lit {
			lit[i] = regexp.QuoteMeta(lit[i])
		}
		l = append(l, enPattern{regexp.MustCompile("(?s)^" + strings.Join(lit, "(.+?)") + "$"), p[1], len(p[0])})
	}
	slices.SortStableFunc(l, func(a, b enPattern) int { return cmp.Compare(b.n, a.n) })
	return
})

// inEnglish translates a message of Ogma. arg translates the values it contains.
func inEnglish(s string, arg func(string) string) string {
	if e, ok := strings.CutPrefix(s, "erreur : "); ok {
		return "error: " + inEnglish(e, arg)
	}
	if s == "chargement" {
		return "loading"
	}
	for _, x := range []string{"", "."} { // the key may have a full stop, or not
		for _, p := range i18nPairs()["en"] {
			if p[0] == s+x {
				return strings.TrimSuffix(p[1], x)
			}
			if x != "" && p[0]+x == s {
				return p[1] + x
			}
		}
	}
	for _, p := range enPatterns() {
		for _, x := range []string{"", "."} {
			m := p.re.FindStringSubmatch(strings.TrimSuffix(s, x))
			if m == nil || x != "" && !strings.HasSuffix(s, x) {
				continue
			}
			i := 0
			return reVerb.ReplaceAllStringFunc(p.to, func(string) string {
				if i++; i >= len(m) {
					return ""
				}
				return arg(m[i])
			}) + x
		}
	}
	if l := strings.Split(s, " · "); len(l) > 1 {
		for i := range l {
			l[i] = inEnglish(l[i], arg)
		}
		return strings.Join(l, " · ")
	}
	return s
}

func asIs(s string) string { return s }

// statusEnglish translates a message made by Ogma alone, values included.
func statusEnglish(s string) string {
	return inEnglish(s, func(x string) string { return inEnglish(x, asIs) })
}

// techEnglish translates what follows the prefix of a line of ogma.log, such as the reason
// after "not received: ".
func techEnglish(line string) string {
	line = strings.Replace(line, "cartouche DTC", "DTC cartridge", 1)
	if head, text, ok := strings.Cut(line, ": "); ok {
		return head + ": " + statusEnglish(text)
	}
	return line
}

// logEnglish translates a line of a flight if Ogma wrote it. The remark of a reported
// fault, or a phrase quoted in a message, stays as it is.
func logEnglish(who, text string) string {
	switch who {
	case "vol":
		if remark, ok := strings.CutPrefix(text, "Défaut signalé : "); ok {
			return "Fault reported: " + remark
		}
		return statusEnglish(text)
	case "info":
		return inEnglish(text, asIs)
	}
	return text
}

// whoEnglish names who speaks in the report.
func whoEnglish(who string) string {
	switch who {
	case "moi":
		return "pilot"
	case "vol":
		return "flight"
	case "bord":
		return "crew"
	}
	return who
}

// Fields written in French up to 0.47.1.
var oldFrench = strings.NewReplacer("° de ", "° from ", ", en vol", ", airborne", ", au sol", ", on the ground")

// inEnglish gives a copy of the report with what Ogma wrote in English.
func (d defect) inEnglish() defect {
	switch d.Mode {
	case "Entre amis":
		d.Mode = "Friends only"
	case "Partagé":
		d.Mode = "Shared"
	}
	d.Place = oldFrench.Replace(d.Place)
	d.Near, d.Lines = slices.Clone(d.Near), slices.Clone(d.Lines)
	for i, x := range d.Near {
		d.Near[i] = oldFrench.Replace(x)
	}
	for i, x := range d.Lines {
		d.Lines[i].Text, d.Lines[i].Lost = logEnglish(x.Who, x.Text), statusEnglish(x.Lost)
	}
	for _, l := range analysis.Legs {
		if l.Key == d.Phase {
			d.Phase = l.In
		}
	}
	return d
}
