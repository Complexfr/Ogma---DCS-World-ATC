package atc

import (
	"testing"
	"time"

	"ogma/internal/domain/atc/model"
)

// Paddles' grade can be read back from the phrase.
func TestPassMark(t *testing.T) {
	s := model.Pass{Start: time.Now(), End: time.Now().Add(16 * time.Second), N: [3]int{4, 4, 4}}
	if m := s.Mark(); m != "O K pass" {
		t.Errorf("%q", m)
	}
	s.Glide = [3]float64{8, 8, 0}
	if m := s.Mark(); m != "no grade" {
		t.Errorf("%q", m)
	}
	if m := (&model.Pass{}).Mark(); m != "" {
		t.Errorf("%q", m)
	}
}
