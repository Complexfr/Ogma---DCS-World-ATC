package atc_test

import (
	"testing"
	"time"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
	"ogma/internal/testkit/simkit"
)

func TestMissions(t *testing.T) {
	r := simkit.NewRig(t, "far")
	r.E.Tasks.Missions = true
	for _, k := range []string{"rescue", "ferry", "passenger", "reconnaissance"} {
		r.E.Tasks.Mission = nil
		r.Side1(station.Awacs, "Magic, Colt 1-1, request "+k+" tasking", "say if you accept")
		m := r.E.Tasks.Mission
		r.Side1(station.Awacs, "Colt 1-1, accept", "tasking confirmed")
		for range 2 {
			at := geo.Vec{}
			switch {
			case m.From != nil && m.Step == 1:
				at = r.E.FieldPos(m.From)
			case m.Dest != nil:
				at = r.E.FieldPos(m.Dest)
			default:
				at = m.Pos(r.E.State)
			}
			done := r.Said("complete")
			for range 170 {
				lat, lon := r.E.F.Geo(at)
				agl := 600.0
				if m.Dest != nil {
					agl = 0
				}
				r.Now = r.Now.Add(time.Second)
				r.E.Tr.Own = nil
				r.E.Tr.SetOwn(traffic.Obs{ID: "1", Type: "F-16C_50", Lat: lat, Lon: lon, AltM: 300, AGLm: agl}, r.Now)
				r.E.Tr.Own.Ground = agl == 0
				r.E.Tasks.MissionTick(r.E.SidePilot(station.Awacs), r.Now.Sub(r.E.SidePilot(station.Awacs).LastAt) > 5*time.Second)
				if done() {
					break
				}
			}
			if done() {
				break
			}
		}
		if r.E.Tasks.Mission != nil {
			t.Errorf("%s: not finished, %+v", k, r.E.Tasks.Mission)
		}
	}
	r.E.Tasks.Missions = false
	r.Side1(station.Awacs, "Magic, Colt 1-1, request tasking", "no tasking")
}
