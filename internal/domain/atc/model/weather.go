package model

import (
	"time"
)

// Mission weather, read by OgmaHook.lua. DCS does not export clouds or visibility:
// they come from the loaded mission file. None of this exists with dynamic
// weather, except the temperature.

type Weather struct {
	At     time.Time // zero: weather unknown
	Sky    string    // "", "few", "scattered", "broken", "overcast"
	SkyOK  bool      // clouds known, even if there are none
	BaseM  float64   // cloud base, metres above sea level
	Precip int       // 0 none, 1 rain, 2 thunderstorm, 3 snow, 4 snowstorm
	VisM   float64   // visibility without the fog, 0 if unknown
	FogM   float64   // visibility in the fog, 0 if there is none
	FogTop float64   // fog top, metres above sea level
	Dust   bool
	Temp   *float64 // at sea level
}
