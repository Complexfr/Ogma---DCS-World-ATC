package mission

import (
	"encoding/json"
)

// Mission maker: a DCS .miz file built from the settings chosen on the /mission
// page. Nothing is read from the DCS folder.

type mizSpot struct {
	Idx     int    // unit.parking
	Name    string // unit.parking_id
	X, Y    float64
	W, L, H float64
	Kind    int // 1 airplanes, 2 helicopters, 4 shelter
}

func (s *mizSpot) UnmarshalJSON(b []byte) error {
	return json.Unmarshal(b, &[]any{&s.Idx, &s.Name, &s.X, &s.Y, &s.W, &s.L, &s.H, &s.Kind})
}
