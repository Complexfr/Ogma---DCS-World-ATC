package analysis

import (
	"time"

	"ogma/internal/domain/atc/model"
)

// Debriefing: each session is kept on this PC, with the grade of each message, the
// flight events and the summary.

type FlightLine struct {
	Time string `json:"time"`
	Who  string `json:"who"` // "moi", "atc" or "vol"
	Text string `json:"text"`
	*model.Grade
	Ph    string  `json:"ph,omitempty"`    // flight phase
	React float64 `json:"react,omitempty"` // delay after the end of the ATC message, seconds
	Dur   float64 `json:"dur,omitempty"`   // speech duration
	Gap   float64 `json:"gap,omitempty"`   // share of silence between words
	Over  bool    `json:"over,omitempty"`  // said while ATC was talking
	Mute  bool    `json:"mute,omitempty"`  // instruction left unanswered
}

type Flight struct {
	ID     string         `json:"id"` // start date and time
	Plane  string         `json:"plane"`
	Field  string         `json:"field"`
	Sim    bool           `json:"sim"`
	Lines  []FlightLine   `json:"lines,omitempty"`
	Said   int            `json:"said"`
	Score  float64        `json:"score"` // average out of 10
	Faults map[string]int `json:"faults"`
	Lands  []string       `json:"lands"`
	Time   map[string]int `json:"phases,omitempty"` // seconds per phase
	Coach  []string       `json:"coach,omitempty"`  // instructor's summary

	Sum    int         `json:"-"`
	Last   time.Time   `json:"-"`
	Ground bool        `json:"-"`
	Down   bool        `json:"-"` // touchdown not graded yet
	Vs     []float64   `json:"-"` // last vertical speeds in flight
	Dirty  bool        `json:"-"`
	Known  bool        `json:"-"`
	Touch  []Touchdown `json:"-"`
	Trail  *Trail      `json:"-"`
}

type Touchdown struct{ Vs, Far float64 }
