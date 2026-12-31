package simkit

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"ogma/assets"
	"ogma/internal/testkit"
)

func Corpus(t testing.TB) (l []string) {
	for _, f := range []string{testkit.Path("testdata/english.txt"), testkit.Path("testdata/french.txt"), testkit.Path("testdata/french-control.txt")} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range strings.Split(string(b), "\n") {
			if x != "" && x[0] != '#' {
				p := strings.Split(x, "|")
				l = append(l, p[len(p)-1])
			}
		}
	}
	for _, m := range regexp.MustCompile(`data-i="[^"]+"[^>]*><b[^>]*>([^<]+)</b>`).FindAllStringSubmatch(string(assets.Guide), -1) {
		l = append(l, m[1])
	}
	return append(l, "", " ", ".", "Colt 1-1", "?!...", "squawk", "0", "9999999999999999999999", "runway 99", "heading 999", "flight level 99999", "point", "é€😀\x00\xff",
		strings.Repeat("runway ", 300), strings.Repeat("1 ", 400), "Colt 1-1 request vectors ILS approach runway 13 to Batumi flight level 0", "minus 5 miles", "Tower", "affirm", "negative",
		"say again", "unable", "roger", "cancel", "standby", "mayday mayday mayday", "pan pan", "ejecting", "request higher", "request flight level 350", "descend 100 feet")
}
