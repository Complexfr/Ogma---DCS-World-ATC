package flightdata

import (
	"fmt"

	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/atc/model"
)

// Plans follows the flight plan.
type Plans struct {
	*desk.Desk

	Plan model.FlightPlan
}

// hhmm is the mission time, as spoken and as written.
func (e *Plans) hhmm() (said, text string) {
	t := e.Clock(e.Now())
	return fmt.Sprintf("%02d%02d", t.Hour(), t.Minute()), fmt.Sprintf("%02d:%02d", t.Hour(), t.Minute())
}
