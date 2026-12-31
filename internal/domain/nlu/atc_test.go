package nlu

import (
	"testing"

	"ogma/internal/domain/geo"
	"ogma/internal/testkit"
)

func TestIntents(t *testing.T) {
	for _, c := range testkit.Phrases {
		p := Parse(c.Text, "Colt 1-1", nil, geo.Batumi)
		if p.Intent != c.Intent || p.Runway != c.Rwy || p.Kind != c.Kind {
			t.Errorf("%q -> %s %.2f runway %q %q (2nd %s %.2f) norm=%q; want %s %q %q", c.Text, p.Intent, p.Score, p.Runway, p.Kind, p.Alt, p.AltScore, p.Norm, c.Intent, c.Rwy, c.Kind)
		}
	}
	if p := Parse("my cat likes purple bananas", "Colt 1-1", nil, geo.Batumi); p.Score >= 0.55 {
		t.Errorf("off-topic phrase understood: %+v", p)
	}
}
