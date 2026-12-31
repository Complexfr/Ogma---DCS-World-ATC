package atc_test

import (
	"strings"
	"testing"
	"time"

	"ogma/internal/domain/atc"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/sim"
)

// A student who only says the prompted phrase must complete a full flight.
func TestSchoolFlight(t *testing.T) {
	for _, place := range []string{"parking", "inbound", "far"} {
		now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
		e := atc.New(geo.Batumi)
		e.Now = func() time.Time { return now }
		e.WindOK, e.WindDir, e.WindKt, e.QNH = true, 300, 6, 1013
		s := sim.New(geo.Batumi)
		s.Place(place)
		p := e.Pilot("own", "Colt 1-1")
		p.Names = []string{"Colt 1-1"}
		var sum, n int
		var log []string
		e.Out = func(_ *model.Pilot, x string) {
			log = append(log, "ATC "+x)
			if strings.Contains(x, "say again") || strings.Contains(x, "did not understand") || strings.Contains(x, "negative") || strings.Contains(x, "you appear") {
				t.Errorf("%s : %s\n%s", place, x, strings.Join(log[max(0, len(log)-4):], "\n"))
			}
		}
		e.Grade = func(_ *model.Pilot, g model.Grade) {
			sum += g.Score
			n++
			if g.Score < 8 {
				t.Errorf("%s : %+v %s", place, g, log[len(log)-1])
			}
		}
		why, done := "", false
		wait := now
		for i := 0; i < 4*60*40 && !done; i++ {
			now = now.Add(250 * time.Millisecond)
			p = e.Pilots["own"]
			s.Step(0.25, p)
			s.Feed(e, now)
			if i%4 != 0 {
				continue
			}
			e.Tick()
			h := e.Coach.Hint(p)
			if o := e.Tr.Own; o != nil && !p.Due(now) { // everything in its own time
				leg, d := o.Leg(e.F, p.Rwy)
				ok := true
				switch {
				case strings.Contains(h.Say, "downwind"):
					ok = leg == "downwind"
				case strings.Contains(h.Say, "final"):
					ok = leg == "final" && d < 3.2*geo.Nm
				case strings.Contains(h.Say, "base"):
					ok = leg == "base"
				case strings.Contains(h.Say, "point ") && p.Via != "":
					ok = o.Pos.Sub(e.F.Point(p.Via).Pos).Len() < 2*geo.Nm
				}
				if !ok {
					continue
				}
			}
			if h.Say != "" && (h.Why != why || p.Due(now)) && now.Sub(wait) > 6*time.Second && now.Sub(p.LastAt) > 4*time.Second {
				why, wait = h.Why, now
				log = append(log, "MOI "+h.Say)
				e.Hear(p, h.Say)
				done = strings.Contains(h.Say, "vacated") && place != "parking" || strings.Contains(h.Say, "leaving")
			}
		}
		t.Logf("%s: %d messages, average %.1f\n%s", place, n, float64(sum)/float64(max(n, 1)), strings.Join(log, "\n"))
		if !done {
			t.Errorf("%s: flight not completed", place)
		}
	}
}
