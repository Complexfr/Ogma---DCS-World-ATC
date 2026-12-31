package play

type campMission struct {
	N     int      `json:"n"`
	Kind  string   `json:"kind"`
	From  string   `json:"from"`
	To    string   `json:"to"`
	Foes  int      `json:"foes"`
	Foe   string   `json:"foe"`
	Az    float64  `json:"az"` // true heading towards the enemy
	Dist  float64  `json:"dist"`
	Why   string   `json:"why"` // consequence of the previous mission
	Time  string   `json:"time"`
	Sky   int      `json:"sky"`
	Made  bool     `json:"made"`
	Path  string   `json:"path"`
	Brief string   `json:"brief"`
	Lat   float64  `json:"lat"` // enemy column
	Lon   float64  `json:"lon"`
	Seen  CampSeen `json:"seen"`
}

// ---- Result -------------------------------------------------------------------

// Guess suggests a result; empty: not enough seen.
func (m *campMission) Guess() string {
	s := m.Seen
	if !s.Flown {
		return ""
	}
	home := s.Landed != ""
	switch m.Kind {
	case CpFerry:
		switch {
		case s.Landed == m.To:
			return CpOK
		case s.Lost:
			return CpFail
		case home:
			return CpPartial
		}
	case CpStrike:
		switch {
		case s.Targets >= 4 && !s.Lost:
			return CpOK
		case s.Targets > 0:
			return CpPartial
		case s.Lost || home:
			return CpFail
		}
	default:
		switch {
		case s.Kills >= m.Foes && !s.Lost:
			return CpOK
		case s.Kills > 0:
			return CpPartial
		case s.Lost || home:
			return CpFail
		}
	}
	return ""
}
