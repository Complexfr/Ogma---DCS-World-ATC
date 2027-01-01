package model

// NoFly is a restricted zone or a range from the DCS mission: a circle, or an
// outline. OgmaHook.lua reads them; only their name tells what they are.
type NoFly struct {
	Map    string
	Name   string
	Lat    float64
	Lon    float64
	Radius float64 // NM; with an outline, distance to the farthest point
	Floor  int     // feet
	Top    int     // feet, 0: no ceiling
	Range  bool    // range, not a restricted zone
	Pts    [][2]float64
}
