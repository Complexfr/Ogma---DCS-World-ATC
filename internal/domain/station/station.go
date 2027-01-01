// Package station names the positions a pilot can call.
package station

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"ogma/internal/config"
)

// Distress frequency: 121.5 and 243.0 MHz, monitored everywhere, even far from any
// airfield.
const Guard = "guard"

var GuardFreqs = []float64{121.5, 243}

// NearGuard says whether a frequency is closer than this to guard.
func NearGuard(f, near float64) bool { return Near(GuardFreqs, f, near) }

// Near says whether one of the frequencies is closer than this to f, in MHz.
func Near(l []float64, f, near float64) bool {
	return slices.ContainsFunc(l, func(x float64) bool { return math.Abs(x-f) < near })
}

// On says whether one of the frequencies is f. A radio does not always give the last
// digits (8.33 kHz channels), so they only have to be close.
func On(l []float64, f float64) bool { return Near(l, f, config.Radio.SameFreq) }

// OnAny says whether the two lists have a frequency in common.
func OnAny(l, m []float64) bool {
	return slices.ContainsFunc(m, func(f float64) bool { return On(l, f) })
}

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
var Shift = map[string]float64{Tower: 0, Ground: config.Radio.GroundShift, Approach: config.Radio.ApproachShift}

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
	Info     = "info" // flight information service (SIV): no clearance, no vectors
	Auto     = "auto" // military self-announce frequency: pilots only, no station listens

	CAG = "CAG"
	CAM = "CAM"

	Visual     = "V" // flight rules
	Instrument = "I"
	Tactical   = "T"
)

// Routes are the positions of an en-route zone.
var Routes = []string{Civil, Military, Info}

func EnRoute(svc string) bool { return svc == Civil || svc == Military || svc == Info }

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
