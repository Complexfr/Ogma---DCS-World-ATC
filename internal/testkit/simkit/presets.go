package simkit

import (
	"testing"

	"ogma/internal/domain/atc/desk"
	"ogma/internal/testkit"
)

func PresetRig(t *testing.T) *Rig {
	r := NewRig(t, "ramp")
	r.E.Tr.Own.Type = "FA-18C_hornet"
	r.E.Presets = &desk.PresetBook{At: r.Now, Own: [][]float64{testkit.HornetPresets, testkit.HornetPresets}, Type: "FA-18C_hornet", Busy: []float64{305, 251}}
	r.E.DealChannels()
	return r
}
