package tactical

import (
	"time"

	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/geo"
)

// Radio missions, requested from AWACS: rescue, ferry, passenger, reconnaissance.
// Picked at random around the aircraft; can be turned off.

const (
	MisRescue = "rescue"
	MisFerry  = "ferry"
	MisVIP    = "vip"
	MisRecon  = "recon"
)

// Mission is the current or offered task.
type Mission struct {
	Kind  string
	At    geo.Vec // in the frame of the reference airfield
	base  *geo.Airfield
	Dest  *geo.Airfield // arrival airfield
	From  *geo.Airfield // passenger to pick up
	Step  int           // 0 offered, 1 under way, 2 second stage
	since time.Time
	limit time.Time
	near  time.Time
}

func (m *Mission) Pos(e *desk.State) geo.Vec {
	return e.F.Local(m.base.Geo(m.At))
}
