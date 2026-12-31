package testkit

import (
	"os"
	"strings"
	"testing"
)

type spokenCase struct {
	Phase, Text, Intent, Rwy, Point string
	Dev                             bool
}

type HeardCase struct {
	Case       int
	Voice, STT string
	Heard      string
}

func LoadCases(t testing.TB) []spokenCase {
	b, err := os.ReadFile(Path("testdata/english.txt"))
	if err != nil {
		t.Fatal(err)
	}
	var l []spokenCase
	dev := false
	for _, x := range strings.Split(string(b), "\n") {
		x = strings.TrimSpace(x)
		if x == "" || x[0] == '#' {
			if strings.HasPrefix(x, "# TUNING") {
				dev = true
			} else if strings.HasPrefix(x, "# HELD OUT") {
				dev = false
			}
			continue
		}
		f := strings.Split(x, "|")
		for len(f) < 5 {
			f = append(f, "")
		}
		l = append(l, spokenCase{f[0], f[4], f[1], f[2], f[3], dev})
	}
	return l
}
