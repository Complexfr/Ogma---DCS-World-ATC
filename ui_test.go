package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// Un élément cité par le script de la fenêtre et absent de la page la bloque.
func TestWindowIds(t *testing.T) {
	b, err := os.ReadFile("assets/ui.html")
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, m := range regexp.MustCompile(`\$\('([\w-]+)'\)`).FindAllStringSubmatch(s, -1) {
		if !strings.Contains(s, `id="`+m[1]+`"`) {
			t.Error("élément absent :", m[1])
		}
	}
	for _, m := range regexp.MustCompile(`(?:boxes|vals|nums)=\[([^\]]*)\]`).FindAllStringSubmatch(s, -1) {
		for _, x := range regexp.MustCompile(`'(\w+)'`).FindAllStringSubmatch(m[1], -1) {
			if !strings.Contains(s, `id="`+x[1]+`"`) {
				t.Error("réglage absent :", x[1])
			}
		}
	}
}
