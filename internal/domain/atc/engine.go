package atc

import (
	"time"

	"ogma/internal/domain/atc/ambiance"
	"ogma/internal/domain/atc/carrier"
	"ogma/internal/domain/atc/civil"
	"ogma/internal/domain/atc/coach"
	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/flightdata"
	"ogma/internal/domain/atc/tactical"
	"ogma/internal/domain/atc/tower"
)

// Engine makes every decision by fixed rules.
type Engine struct {
	*desk.Desk
	Transponder *flightdata.Transponder
	Slotter     *flightdata.Slotter
	Plans       *flightdata.Plans
	Runway      *tower.Runway
	Ground      *tower.Ground
	Diverts     *tower.Diverts
	Vectors     *tower.Vectors
	Strips      *tower.Strips
	Wing        *tower.Wing
	Instruments *civil.Instruments
	Regimes     *civil.Regimes
	Information *civil.Information
	Banter      *ambiance.Banter
	Orders      *ambiance.Orders
	Zones       *tactical.Zones
	Carrier     *carrier.Carrier
	Ranges      *tactical.Ranges
	Codes       *tactical.Codes
	Raids       *tactical.Raids
	Intercept   *tactical.Intercept
	Tasks       *tactical.Tasks
	AwacsDesk   *tactical.AwacsDesk
	Surprises   *ambiance.Surprises
	Coach       *coach.Coach
	SideLast    string
	SideAt      time.Time
	banks       []bankAt
	lastAt      time.Time
	agreed      map[string]string // phrases whose request the pilot has confirmed, in this session
	Gear        float64           // gear: 0 up, 1 down
	GearAt      time.Time
	GearSeen    bool
}

// wire gives each position the others it needs, from the lowest to the highest.
func wire(s *desk.State) *Engine {
	d := desk.NewDesk(s)
	e := &Engine{Desk: d}
	e.Transponder = &flightdata.Transponder{Desk: d}
	e.Slotter = &flightdata.Slotter{Desk: d}
	e.Plans = &flightdata.Plans{Desk: d}
	e.Runway = &tower.Runway{Desk: d, Slotter: e.Slotter}
	e.Ground = &tower.Ground{Desk: d, Transponder: e.Transponder, Slotter: e.Slotter, Plans: e.Plans, Runway: e.Runway}
	e.Diverts = &tower.Diverts{Desk: d}
	e.Vectors = &tower.Vectors{Desk: d, Runway: e.Runway, Ground: e.Ground, Diverts: e.Diverts}
	e.Strips = &tower.Strips{Desk: d, Runway: e.Runway, Ground: e.Ground, Diverts: e.Diverts}
	e.Wing = &tower.Wing{Desk: d}
	e.Instruments = &civil.Instruments{Desk: d, Transponder: e.Transponder, Plans: e.Plans, Runway: e.Runway, Vectors: e.Vectors}
	e.Regimes = &civil.Regimes{Desk: d, Transponder: e.Transponder, Instruments: e.Instruments}
	e.Information = &civil.Information{Desk: d, Transponder: e.Transponder, Regimes: e.Regimes}
	e.Banter = &ambiance.Banter{Desk: d}
	e.Orders = &ambiance.Orders{Desk: d, Banter: e.Banter}
	e.Zones = &tactical.Zones{Desk: d}
	e.Carrier = &carrier.Carrier{Desk: d}
	e.Ranges = &tactical.Ranges{Desk: d, Transponder: e.Transponder, Regimes: e.Regimes, Zones: e.Zones}
	e.Codes = &tactical.Codes{Desk: d}
	e.Raids = &tactical.Raids{Desk: d}
	e.Intercept = &tactical.Intercept{Desk: d, Ranges: e.Ranges}
	e.Tasks = &tactical.Tasks{Desk: d}
	e.AwacsDesk = &tactical.AwacsDesk{Desk: d, Diverts: e.Diverts, Wing: e.Wing, Ranges: e.Ranges, Raids: e.Raids, Intercept: e.Intercept, Tasks: e.Tasks}
	e.Surprises = &ambiance.Surprises{Desk: d, Diverts: e.Diverts, Banter: e.Banter, Tasks: e.Tasks}
	e.Coach = &coach.Coach{Desk: d}
	return e
}
