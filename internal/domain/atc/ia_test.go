package atc_test

import (
	"strings"
	"testing"

	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
	"ogma/internal/testkit/simkit"
)

func TestAITraffic(t *testing.T) {
	r := simkit.NewRig(t, "hold")
	var sent []string
	r.E.Order = func(v string, a ...string) { sent = append(sent, v+" "+strings.Join(a, " ")) }
	r.P.Rwy, r.P.Phase, r.P.Svc = "31", model.PhHold, station.Tower
	d := 5 * geo.Nm
	at := func() {
		p := geo.Batumi.From("31", d, 0)
		r.Put("ia", "F-15C", "", p, 1800, 180, geo.Batumi.RwyHdg("31"))
		r.E.Tr.Others["ia"].Pilot = "ia"
	}
	for i := 0; i < 12; i++ {
		at()
		r.Run(1)
	}
	if strings.Join(sent, ",") != "hold ia" {
		t.Fatal("hold:", sent)
	}
	if l := r.E.Banter.Chatter(true, nil); len(l) != 1 || l[0].Svc != station.Tower || len(l[0].Lines) != 2 || !strings.Contains(l[0].Lines[0].Text, "orbit present position") {
		t.Error(l)
	}
	r.P.Phase = model.PhDep
	at()
	r.Run(2)
	if strings.Join(sent, ",") != "hold ia,go ia" {
		t.Error("release:", sent)
	}
}
