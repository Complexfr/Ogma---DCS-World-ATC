package phrase

import (
	"testing"
)

func TestSpoken(t *testing.T) {
	for in, want := range map[string]string{
		"Colt 1-1, runway 31, wind 290 degrees 6 knots":            "Colt one one, runway three one, wind two niner zero degrees six knots",
		"F-GABC, QNH 1015, 1500 feet, traffic 11 o'clock, 3 miles": "foxtrot golf alfa bravo charlie, Q N H one zero one five, one thousand five hundred feet, traffic eleven o'clock, three miles",
		"follow F-16 on 10 mile final, altimeter 29.92":            "follow F sixteen on ten mile final, altimeter two niner niner two",
	} {
		if g := Spoken(in); g != want {
			t.Errorf("%q\n  -> %q\n want %q", in, g, want)
		}
	}
}
