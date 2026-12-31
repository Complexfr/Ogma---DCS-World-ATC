package dcs

import (
	"strings"
	"testing"
)

func TestWrap(t *testing.T) {
	l := Wrap("Colt 1-1, Batumi Tower, wind 250 degrees 5 knots, runway 13, cleared for take-off", 30)
	if len(l) != 3 || len(l[0]) > 30 || strings.Join(l, " ") != "Colt 1-1, Batumi Tower, wind 250 degrees 5 knots, runway 13, cleared for take-off" {
		t.Fatalf("%q", l)
	}
}
