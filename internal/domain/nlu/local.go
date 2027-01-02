package nlu

import (
	"regexp"
	"slices"
	"strings"

	"ogma/assets"
	"ogma/internal/domain/geo"
)

// Local procedures: named visual departures and recoveries, specific to a base.

type localPoint struct {
	name     string
	lat, lon float64
}

var reLocal = map[string]*regexp.Regexp{} // one expression per airfield

const localKind = `(?:low |north |west |one |two |three |four |five )?(departures?|recover(?:y|ies)|arrivals?|transition|route)`

var reLocalList = regexp.MustCompile(`\b(what|which|say|list|available|any)\b.*\b(departures|departure are|recoveries|arrivals|local procedures?|vfr procedures?)\b`)

// UseLocal installs the procedures in the airfields, and returns the lines it refuses. Call it
// once, before any conversation.
func UseLocal(text string) (bad []string) {
	fields, bad := ParseLocal(text)
	for _, l := range fields {
		if l.empty() {
			continue
		}
		f := geo.FieldNamed(l.MapName, l.Field)
		if err := l.listen(f); err != nil {
			bad = append(bad, err.Error())
			continue
		}
		for _, s := range f.Strips {
			l.install(s)
		}
	}
	nameCache.Clear()
	return bad
}

func init() { UseLocal(assets.Procedures) }

// localWords gives the words in which LocalAsk finds its answer.
func localWords(f *geo.Airfield, norm string) string {
	s := reLocalList.FindString(norm)
	if re := reLocal[f.Map+f.Name]; re != nil {
		s += " " + re.FindString(strings.ReplaceAll(norm, "point_", ""))
	}
	return s
}

// LocalAsk looks for a named procedure in a message.
func LocalAsk(f *geo.Airfield, norm string) (name string, rec, ok bool) {
	if f == nil {
		return
	}
	norm = strings.ReplaceAll(norm, "point_", "")
	if re := reLocal[f.Map+f.Name]; re != nil {
		if m := re.FindStringSubmatch(norm); m != nil {
			said := m[1] + m[3]
			rec = strings.HasPrefix(m[2], "recover") || strings.HasPrefix(m[2], "arriv") || m[3] != "" && !strings.HasPrefix(m[0], "depart")
			for _, want := range []bool{true, false} { // the requested kind first
				for _, p := range f.Locals {
					if slices.Contains(p.Alts, said) && (p.Rec == rec) == want {
						return p.Name, p.Rec, true
					}
				}
			}
		}
	}
	return "", false, len(f.Locals) > 0 && reLocalList.MatchString(norm)
}
