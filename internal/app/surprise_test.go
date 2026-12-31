package app

import (
	"testing"

	"ogma/internal/app/core"
	"ogma/internal/testkit/simkit"
)

// Off by default, and nothing happens before the due time.
func TestSurpriseOff(t *testing.T) {
	if core.Defaults().Surprise {
		t.Fatal("ticked by default")
	}
	r := simkit.NewRig(t, "inbound")
	r.Hear("Batumi Tower, Colt 1-1, inbound for landing")
	r.Run(3600)
	if r.E.Air.Sur.Kind != "" || r.E.Shut(r.E.F) != nil {
		t.Error("surprise although the option is off")
	}
}
