package app

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"ogma/internal/testkit"
)

// An element referenced by the window's script but missing from the page blocks it.
func TestWindowIds(t *testing.T) {
	b, err := os.ReadFile(testkit.Path("assets/ui.html"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, m := range regexp.MustCompile(`\$\('([\w-]+)'\)`).FindAllStringSubmatch(s, -1) {
		if !strings.Contains(s, `id="`+m[1]+`"`) {
			t.Error("missing element:", m[1])
		}
	}
	for _, m := range regexp.MustCompile(`(?:boxes|vals|nums)=\[([^\]]*)\]`).FindAllStringSubmatch(s, -1) {
		for _, x := range regexp.MustCompile(`'(\w+)'`).FindAllStringSubmatch(m[1], -1) {
			if !strings.Contains(s, `id="`+x[1]+`"`) {
				t.Error("missing setting:", x[1])
			}
		}
	}
}
