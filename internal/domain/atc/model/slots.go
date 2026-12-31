package model

import (
	"time"

	"ogma/internal/domain/geo"
)

type Slot struct {
	At    time.Time
	Arr   bool
	Heavy bool
	F     *geo.Airfield
}
