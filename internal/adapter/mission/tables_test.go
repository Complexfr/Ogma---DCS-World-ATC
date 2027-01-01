package mission

import (
	"testing"

	"ogma/internal/domain/geo"
)

// The maps give words that only the mission maker understands.
func TestLandWords(t *testing.T) {
	for _, l := range geo.Lands {
		if mizKinds[l.Traffic] == nil {
			t.Errorf("[%s] traffic = %s", l.Name, l.Traffic)
		}
		for _, x := range append(l.Blue, l.Red...) {
			if mizFoes[x] == nil || MizAll().Plane(x) == nil {
				t.Errorf("[%s] unknown opponent: %s", l.Name, x)
			}
		}
		if (MizAll().Maps[l.Name] != nil) != l.Parking {
			t.Errorf("[%s] parking = %v", l.Name, l.Parking)
		}
	}
}

// What each ship can guide: a system that it does not have would stop the script of the mission.
func TestShipSignals(t *testing.T) {
	for id, want := range map[string]int{"CVN_73": 4, "Stennis": 4, "LHA_Tarawa": 2, "KUZNECOW": 1} {
		k := &mizMaker{}
		k.q.Boat, k.q.BoatCh = id, 73
		if n := len(k.shipSignals()); n != want {
			t.Errorf("%s: %d systems, want %d", id, n, want)
		}
	}
}
