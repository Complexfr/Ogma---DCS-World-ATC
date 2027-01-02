package dcs

import (
	"ogma/internal/domain/traffic"
)

// ---- UDP reception ---------------------------------------------------------

// Kind says what a message is about.
type Kind string

// The letters are in the scripts of installed copies: they cannot change. Two scripts use "w" and "b",
// each for its own purpose: see ExportMsg.Kind.
const (
	// OgmaExport.lua: the flight.
	KindOwn     Kind = "o" // the player's aircraft
	KindDenied  Kind = "s" // the server does not let it be read
	KindWorld   Kind = "world"
	KindWeapons Kind = "weapons"
	KindTargets Kind = "g" // objects on the ground

	// OgmaHook.lua: the game around the flight.
	KindOverlay Kind = "h" // the subtitles are shown
	KindChat    Kind = "c"
	KindCrew    Kind = "y"
	KindOrders  Kind = "x" // what OgmaMission.lua answers
	KindRights  Kind = "e" // also from OgmaExport.lua
	KindTheatre Kind = "t"
	KindArea    Kind = "z"
	KindAwacs   Kind = "a"
	KindPresets Kind = "p"
	KindWeather Kind = "m"

	// OgmaPanel.lua: the window of Ogma in DCS.
	KindWindow Kind = "w" // open or closed
	KindMoved  Kind = "q"
	KindClick  Kind = "b"

	KindUnknown Kind = "" // from a newer script, or not from a script: nothing is done
)

// ExportMsg is a message of the scripts of DCS. Each kind fills its own fields.
type ExportMsg struct {
	K, ID, Type, Pilot string
	Text               string // game chat message
	Lat, Lon, Alt, AGL float64
	Gear, Bank         *float64
	MmHg               float64
	WN, WE             *float64
	Side               string
	X, Y               float64 // position of the Ogma window in DCS
	TOD                float64 // mission time, in seconds
	Own, OK            *bool
	Obj, MP, Host      *bool // export rights, multiplayer game, game hosted here
	L                  [][]any
	R                  *[][]float64 // cockpit radios: device, frequency in Hz, on or off
	V                  int          // link version
	RN                 int          // radio devices without a usable frequency
	Heli               bool         // the player's aircraft is a helicopter

	// Mission weather (OgmaHook.lua).
	Dyn               bool     // dynamic weather: clouds, visibility and surface wind unknown
	T, Dens           *float64 // temperature, cloud density from 0 to 10
	Vis, Base         float64  // metres
	Preset            string
	Prec              int
	Fog, FogTop, Dust float64

	// Preset channels of an aircraft in the mission (OgmaHook.lua).
	Ch        [][]float64
	Av        []float64 // frequencies of the other flights and ships
	Dtc, File string
	Who       []string // other players in the same aircraft

	// Mission zone (OgmaHook.lua): number, outline, or radius in metres.
	N      int
	End    bool
	Radius float64
	Pts    [][2]float64
}

// Kind tells "w" and "b" apart: only OgmaExport.lua, for aircraft and weapons, sends a list with them,
// even an empty one. Nothing else may read K.
func (m ExportMsg) Kind() Kind {
	if m.L != nil {
		switch m.K {
		case "w":
			return KindWorld
		case "b":
			return KindWeapons
		}
	}
	switch k := Kind(m.K); k {
	case KindOwn, KindDenied, KindTargets,
		KindOverlay, KindChat, KindCrew, KindOrders, KindRights, KindTheatre, KindArea, KindAwacs, KindPresets, KindWeather,
		KindWindow, KindMoved, KindClick:
		return k
	}
	return KindUnknown // "world" and "weapons" too: names of Ogma, no script sends them
}

// Objects reads the list of a world message. An older script sends shorter rows: 6 values at first, then
// 9 with the side, the kind and the heading, then 10 with the helicopters.
func (m ExportMsg) Objects() (l, ships []traffic.Obs) {
	for _, r := range m.L {
		if len(r) < 6 {
			continue
		}
		s := func(i int) string { v, _ := r[i].(string); return v }
		f := func(i int) float64 { v, _ := r[i].(float64); return v }
		o := traffic.Obs{ID: "x" + s(0), Type: s(1), Pilot: s(2), Lat: f(3), Lon: f(4), AltM: f(5), AGLm: -1}
		if len(r) >= 9 {
			o.Side, o.Hdg = s(6), f(8)
			if o.Land = f(7) == 2; o.Land || f(7) == 3 {
				ships = append(ships, o)
				continue
			}
			o.Heli = len(r) > 9 && f(7) == 1 && f(9) == 2 // not sent by an older script
		}
		l = append(l, o)
	}
	return
}
