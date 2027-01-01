package dcs

import (
	"ogma/internal/domain/aircraft"
	"ogma/internal/domain/traffic"
)

// ---- UDP reception ---------------------------------------------------------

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
			if len(r) > 9 && f(7) == 1 && f(9) == 2 { // not sent by an older script
				aircraft.Rotor(o.Type)
			}
		}
		l = append(l, o)
	}
	return
}
