package atc_test

import (
	"testing"

	"ogma/internal/domain/atc/model"
	"ogma/internal/testkit/simkit"
)

func TestTargetedQuestions(t *testing.T) {
	r := simkit.NewRig(t, "hold")
	p := r.P
	p.Phase, p.Rwy = model.PhHold, "13"
	r.Hear("Colt 1-1, banana helicopter spoon")
	r.Want("ready for line-up")
	r.Hear("affirm")
	r.Cleared()
	r = simkit.NewRig(t, "inbound")
	r.Hear("inbound for landing")
	r.Hear("Colt 1-1, banana helicopter spoon")
	r.Want("say your position")
}
