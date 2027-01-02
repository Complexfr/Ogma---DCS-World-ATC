package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// sections are what every record of docs/adr has.
var sections = strings.Fields("Context Decision Diagram Bug_avoided Guard Consequences")

var named = regexp.MustCompile(`docs/adr/(\d{4})`)

// records lists the records of docs/adr that are not in the index or that lack a section, and the
// records named in the code that do not exist.
func records() (bad []string) {
	index, err := os.ReadFile("docs/adr/README.md")
	if err != nil {
		return []string{err.Error()}
	}
	have := map[string]bool{}
	files, _ := filepath.Glob("docs/adr/[0-9]*.md")
	for _, f := range files {
		name := filepath.Base(f)
		have[name[:4]] = true
		if !strings.Contains(string(index), "]("+name+")") {
			bad = append(bad, name+" is not in docs/adr/README.md")
		}
		b, err := os.ReadFile(f)
		if err != nil {
			bad = append(bad, err.Error())
			continue
		}
		for _, s := range missing(string(b)) {
			bad = append(bad, name+" has no section "+s)
		}
	}
	for _, f := range append(goFiles(), "AGENTS.md") {
		b, _ := os.ReadFile(f)
		for _, m := range named.FindAllStringSubmatch(string(b), -1) {
			if !have[m[1]] {
				bad = append(bad, f+" names "+m[0]+", which does not exist")
			}
		}
	}
	return
}

// missing gives the sections that a record lacks, or that are empty.
func missing(text string) (l []string) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	for _, s := range sections {
		s = strings.ReplaceAll(s, "_", " ")
		_, body, ok := strings.Cut(text, "\n## "+s+"\n")
		body, _, _ = strings.Cut(body, "\n## ")
		if !ok || strings.TrimSpace(body) == "" {
			l = append(l, s)
		}
	}
	return
}
