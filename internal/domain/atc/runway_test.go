package atc

import (
	"strings"
	"testing"

	"ogma/internal/domain/geo"
)

func TestRunwayClearFrench(t *testing.T) {
	for _, s := range []string{"la piste est libre", "il n'y a personne sur la piste"} {
		e := New(geo.Batumi)
		e.French = true
		if got := e.English(s); !strings.Contains(got, "runway is clear") {
			t.Errorf("%q -> %q", s, got)
		}
	}
}
