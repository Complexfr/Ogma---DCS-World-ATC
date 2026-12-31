package atc

import (
	"testing"

	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/french"
)

func TestSaidChannel(t *testing.T) {
	for s, n := range map[string]int{"push channel niner, Colt 1-1": 9, "going channel one four Colt 1-1": 14, "channel fourteen": 14, "Switching button twenty, Colt 1-1": 20, "Channel 5, Colt one one": 5,
		"push 7": 7, "pushing tactical": 0, "Colt 1-1, pushing": 0, "contact Marshal": 0} {
		if x := desk.SaidChannel(s); x != n {
			t.Errorf("%q: %d, want %d", s, x, n)
		}
	}
	if x := desk.SaidChannel(french.FromFrench("je passe canal quinze, Colt 1-1")); x != 15 {
		t.Error(x, french.FromFrench("je passe canal quinze, Colt 1-1"))
	}
}
