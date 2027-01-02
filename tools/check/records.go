package main

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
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
	var names []string
	files, _ := filepath.Glob("docs/adr/[0-9]*.md")
	for _, f := range files {
		name := filepath.Base(f)
		have[name[:4]], names = true, append(names, name)
		b, err := os.ReadFile(f)
		if err != nil {
			bad = append(bad, err.Error())
			continue
		}
		for _, s := range missing(string(b)) {
			bad = append(bad, name+" has no section "+s)
		}
	}
	bad = append(bad, unlisted(string(index), names)...)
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

var linked = regexp.MustCompile(`\]\((\d{4}[^)#]*\.md)`)

// unlisted compares the index with the records there are: each has its line and its own number.
func unlisted(index string, names []string) (bad []string) {
	listed, number := map[string]bool{}, map[string]bool{}
	for _, m := range linked.FindAllStringSubmatch(index, -1) {
		if listed[m[1]] = true; !slices.Contains(names, m[1]) {
			bad = append(bad, "docs/adr/README.md names "+m[1]+", which does not exist")
		}
	}
	for _, n := range names {
		if !listed[n] {
			bad = append(bad, n+" is not in docs/adr/README.md")
		}
		if number[n[:4]] {
			bad = append(bad, n+" has the number of another record")
		}
		number[n[:4]] = true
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
