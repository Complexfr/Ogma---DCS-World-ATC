package mission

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
