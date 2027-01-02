package web

import (
	"ogma/internal/app/cockpit"
	"ogma/internal/app/core"
	"ogma/internal/app/radio"
	"ogma/internal/domain/atc/model"
)

// Shown is the state that the window and the phone both show. The phone gets nothing else: it is read on
// the local network.
type Shown struct {
	Log      []core.Entry    `json:"log"`
	Last     int             `json:"last"`
	Traffic  []core.Point    `json:"traffic"`
	Ships    []core.Point    `json:"ships"`
	Own      *core.Point     `json:"own"`
	DCS      string          `json:"dcs"`
	DCSColor string          `json:"dcsColor"`
	Hint     model.Hint      `json:"hint"`
	Zones    []cockpit.Shape `json:"zones"`
	Path     Path            `json:"path"`
	Arr      string          `json:"arr"`
	Dep      string          `json:"dep"`
	Wind     string          `json:"wind"`
	QNH      string          `json:"qnh"`
	Wx       string          `json:"wx"`
	Field    core.FieldInfo  `json:"field"`
	Check    radio.CheckInfo `json:"check"`
}

// Path is the route given by ATC, and the other airfields of the map, in NM.
type Path struct {
	L      [][2]float64 `json:"l"`
	Fields []Place      `json:"fields"`
}

// Place is a name on the map.
type Place struct {
	Name string  `json:"name"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
}
