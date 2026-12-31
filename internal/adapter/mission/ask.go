package mission

import (
	"slices"

	"ogma/internal/domain/geo"
)

type Ask struct {
	Name, Map, From, To, Plane, Side string
	Seats                            int
	Mates                            []string // aircraft of players 2 to 8, empty: the same
	Host                             bool     // mission to host: every slot is multiplayer
	Start                            string   // cold, hot, runway, air, ship
	Az, Dist, Alt                    float64
	Fuel                             float64
	Call, CallN                      int

	Date, Time string
	Cloud      string
	Base       float64 // feet
	Temp       float64
	QNH        float64 // hPa
	Wind       [3]MizWind
	Turb       float64
	Vis        float64 // km
	Fog        bool
	FogVis     float64 // m
	FogTop     float64 // feet

	Arr, Dep, Loc int
	Every         float64 // minutes
	Flow          bool    // continuous traffic: endless departures and arrivals
	Most          int     // maximum continuous traffic aircraft at the same time
	Kind          string  // mixed, transport, fighter, helicopter, vintage

	Foes             int
	Foe, Skill       string
	FoeAz, FoeDist   float64
	FoeAlt           float64
	FoeArmed, FoeCum bool // FoeCum: they come towards the airfield

	Awacs     bool
	AwacsCall int
	Tanker    string // "", KC-135…
	TankAlt   float64
	TankKt    float64
	TankCh    int

	Boat             string
	BoatCh, BoatIcls int

	Range     bool
	RangeDist float64
	NoFly     bool
	NfAz      float64
	NfDist    float64
	NfRad     float64
	NfTop     float64
	Dyn       bool

	Tag    string  `json:"-"` // campaign: added to names, to recognise the mission in flight
	Strike *Strike `json:"-"` // enemy column instead of the range
}

// named adds the campaign tag to a group name.
func (q *Ask) named(s string) string {
	if q.Tag == "" {
		return s
	}
	return s + " " + q.Tag
}

// limitTraffic keeps the other aircraft, friends and foes, within reason.
func (q *Ask) limitTraffic() {
	q.Arr, q.Dep, q.Loc = max(0, min(q.Arr, 12)), max(0, min(q.Dep, 12)), max(0, min(q.Loc, 6))
	q.Every, q.Most = InRange(q.Every, 1, 60, 5), InRange(q.Most, 2, 20, 8)
	if mizKinds[q.Kind] == nil {
		q.Kind = "mixte"
	}
	q.Foes = max(0, min(q.Foes, 8))
	if mizFoes[q.Foe] == nil {
		q.Foe = "MiG-29S"
	}
	if !slices.Contains(MizSkills, q.Skill) {
		q.Skill = "Good"
	}
	q.FoeDist, q.FoeAlt = InRange(q.FoeDist, 15, 150, 60), InRange(q.FoeAlt, 1000, 45000, 20000)
}

// limitSupport checks the AWACS, the tanker and the ship.
func (q *Ask) limitSupport() {
	q.AwacsCall = InRange(q.AwacsCall, 1, 5, 2)
	if q.Tanker != "" && !slices.Contains(mizTanks, q.Tanker) {
		q.Tanker = "KC-135"
	}
	q.TankAlt, q.TankKt = InRange(q.TankAlt, 3000, 32000, 20000), InRange(q.TankKt, 180, 330, 280)
	q.TankCh, q.BoatCh, q.BoatIcls = InRange(q.TankCh, 1, 126, 25), InRange(q.BoatCh, 1, 126, 74), InRange(q.BoatIcls, 1, 20, 11)
	if q.Boat != "" && !slices.ContainsFunc(mizBoats, func(b mizShip) bool { return b.ID == q.Boat }) {
		q.Boat = "Stennis"
	}
}

// limitAreas checks the range, the closed area and the directions.
func (q *Ask) limitAreas() {
	q.RangeDist = InRange(q.RangeDist, 8, 60, 20)
	q.NfDist, q.NfRad, q.NfTop = InRange(q.NfDist, 5, 80, 20), InRange(q.NfRad, 1, 15, 4), max(0, min(q.NfTop, 60000))
	for _, v := range []*float64{&q.Az, &q.FoeAz, &q.NfAz} {
		if *v < 0 || *v > 360 {
			*v = -1 // left to Ogma
		}
	}
}

func (q *Ask) limitWeather() {
	q.Vis, q.FogVis, q.FogTop = InRange(q.Vis, 1, 80, 80), InRange(q.FogVis, 100, 6000, 1500), InRange(q.FogTop, 100, 3000, 600)
	q.QNH = InRange(q.QNH, 950, 1050, 1013.25)
	q.Temp = max(-40, min(q.Temp, 50))
	q.Turb = max(0, min(q.Turb, 60))
	for i := range q.Wind {
		q.Wind[i].Kt, q.Wind[i].Dir = max(0, min(q.Wind[i].Kt, 100)), geo.Norm360(q.Wind[i].Dir)
	}
	q.Base = max(0, min(q.Base, 18000))
}
