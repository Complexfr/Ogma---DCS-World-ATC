// Package station names the positions a pilot can call.
package station

import (
	"fmt"
	"strings"
)

// Distress frequency: 121.5 and 243.0 MHz, monitored everywhere, even far from any
// airfield.
const Guard = "guard"

// Operations: forward air controller, range, alert, return to base and search for
// ejected crews.
const (
	Range = "range"
	Jtac  = "jtac"
)

// Control positions: each one listens only to its own frequency.
const (
	Ground   = "ground"
	Tower    = "tower"
	Approach = "approach"
)

var Names = map[string]string{Ground: "Ground", Tower: "Tower", Approach: "Approach"}

// DCS gives only one frequency per airfield and band: the tower's. Ground and
// approach are derived from it by a fixed offset.
var Shift = map[string]float64{Tower: 0, Ground: 0.2, Approach: 0.4}

func Mhz(l []float64) string {
	var o []string
	for _, f := range l {
		o = append(o, fmt.Sprintf("%.3f", f))
	}
	return strings.Join(o, " et ")
}

// En-route units and flight regimes. In France: CAG (civil, V or I) and CAM
// (military, V, I or T). In English: GAT and OAT.
const (
	Civil    = "control"
	Military = "military"

	CAG = "CAG"
	CAM = "CAM"
)

func EnRoute(svc string) bool { return svc == Civil || svc == Military }

func OfRegime(reg string) string {
	if reg == CAM {
		return Military
	}
	return Civil
}

// Stations without an airfield: AWACS and carrier. Their contact is independent of
// the ATC one: you talk to the tower on one radio, to the AWACS on the other.
const (
	Awacs   = "awacs"
	Marshal = "marshal"
	Boat    = "boat"   // carrier tower, then LSO
	BoatApp = "catcca" // carrier approach, Case II and III
)

var Sides = []string{Awacs, Marshal, Boat, BoatApp, Jtac, Range}

var SideNames = map[string]string{Guard: "Guard", Awacs: "Magic", Marshal: "Marshal", Boat: "Carrier Tower", BoatApp: "Carrier Approach", Jtac: "Warrior", Range: "Range Control"}

func IsSide(svc string) bool { return SideNames[svc] != "" }

// OwnStation: a station without a carrier, with its own contact.
func OwnStation(svc string) bool {
	return svc == Awacs || svc == Guard || svc == Jtac || svc == Range
}
