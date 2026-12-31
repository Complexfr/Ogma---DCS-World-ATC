package model

import (
	"ogma/internal/domain/geo"
)

// FlightPlan is what control keeps from the filed flight plan.
type FlightPlan struct {
	Dest  *geo.Airfield
	Level int
	File  *Filed // full plan, nil for an old setting
	Save  func()
}

func (f FlightPlan) Dirty() {
	if f.Save != nil {
		f.Save()
	}
}
