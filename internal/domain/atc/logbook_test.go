package atc

import (
	"testing"
	"time"
)

// Paddles' grade can be read back from the phrase.
func TestPassMark(t *testing.T) {
	s := Pass{start: time.Now(), end: time.Now().Add(16 * time.Second), n: [3]int{4, 4, 4}}
	if m := s.mark(); m != "O K pass" {
		t.Errorf("%q", m)
	}
	s.glide = [3]float64{8, 8, 0}
	if m := s.mark(); m != "no grade" {
		t.Errorf("%q", m)
	}
	if m := (&Pass{}).mark(); m != "" {
		t.Errorf("%q", m)
	}
}
