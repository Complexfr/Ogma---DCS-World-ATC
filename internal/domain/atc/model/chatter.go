package model

import (
	"time"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
	"ogma/internal/domain/traffic"
)

// Voices best understood by a recogniser, in a test of 181 voices.
var ClearVoices = []int{75, 90, 140, 175, 205, 270, 285, 300, 305, 335, 390, 395, 435, 450, 455, 475, 490, 495, 505, 550, 565, 570, 580, 585, 595, 625, 635, 680, 685, 690, 695, 700, 725, 745, 750, 775, 790, 900}

var VoiceSlot = map[string]int{station.Tower: 0, station.Ground: 1, station.Approach: 2, station.Civil: 3, station.Military: 4, station.Awacs: 5, station.Marshal: 6, station.Boat: 7, station.BoatApp: 3, station.Jtac: 9, station.Range: 10, "atis": 8}

// Line is one phrase of the radio chatter.
type Line struct {
	Who   string // station or callsign
	Text  string
	Pilot bool
	Voice int
}

// Talk is an exchange between ATC and another aircraft, on one frequency.
type Talk struct {
	F     *geo.Airfield
	Svc   string
	Lines []Line
	At    time.Time // not before
	Busy  bool      // a phrase is being transmitted
	Next  time.Time // next phrase, not before
}

// chatState tracks what has already been said about another aircraft.
type ChatState struct {
	Stage  string
	At     time.Time
	Call   string
	Parked geo.Vec
	Still  time.Time // stationary since
	Rwy    string    // runway cleared for takeoff
	Seen   bool
}

func Helo(typ string) bool { return traffic.SpokenType(typ) == "helicopter" }
