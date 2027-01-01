package main

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
)

const knownFile = "tools/airfields/known.txt"

// accepted has the findings looked at and kept, each with the reason.
type accepted map[string]string

func readKnown() (accepted, error) {
	b, err := os.ReadFile(knownFile)
	if err != nil {
		return nil, err
	}
	return parseKnown(string(b))
}

// parseKnown reads lines such as "Syrie|Hama|route 27 = no taxiway at this threshold in DCS".
func parseKnown(text string) (accepted, error) {
	m := accepted{}
	for i, l := range strings.Split(text, "\n") {
		if l = strings.TrimSpace(l); l == "" || l[0] == '#' {
			continue
		}
		key, why, _ := strings.Cut(l, " = ")
		if strings.Count(key, "|") != 2 || strings.TrimSpace(why) == "" || m[key] != "" {
			return nil, fmt.Errorf("%s:%d: Map|Airfield|rule = reason, once", knownFile, i+1)
		}
		m[key] = why
	}
	return m, nil
}

// compare returns what is not accepted, and the accepted lines that no longer serve, among
// those that seen covers.
func (m accepted) compare(l []finding, seen func(finding) bool) (bad []string) {
	left := maps.Clone(m)
	for _, f := range l {
		if m[f.key()] == "" {
			bad = append(bad, f.key()+": "+f.text)
		}
		delete(left, f.key())
	}
	for _, k := range slices.Sorted(maps.Keys(left)) {
		i := strings.LastIndex(k, "|")
		if seen(finding{field: k[:i], rule: k[i+1:]}) {
			bad = append(bad, k+": solved, remove this line from "+knownFile)
		}
	}
	slices.Sort(bad)
	return bad
}
