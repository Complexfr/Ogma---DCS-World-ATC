package atc_test

import (
	"testing"

	"ogma/internal/testkit/simkit"
)

func TestQFE(t *testing.T) {
	r := simkit.NewRig(t, "far")
	r.E.QNH = 998
	r.Hear("Batumi Tower, Colt 1-1, request QNH")
	r.Want("QNH 998 hectopascals")
	r.Hear("request QFE")
	r.Want("QFE 99")
}
