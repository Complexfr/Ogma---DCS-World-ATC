package sim

import (
	"testing"

	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
)

// A new session forgets the pilot while the aircraft lines up: the simulator goes on.
func TestLineupWithoutPilot(t *testing.T) {
	s := New(geo.Batumi)
	s.phase = model.PhTakeoff
	s.reached("aligne", nil)
	s.Step(0.25, nil)
}
