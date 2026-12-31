package model

import (
	"regexp"
	"time"
)

const (
	PlanCode = "OGMA-PLAN:"
)

// Filed is a plan kept by Ogma, with its life cycle.
type Filed struct {
	ID   string    `json:"id"`
	Src  string    `json:"src"`  // "ici", "fichier" or "srs"
	From string    `json:"from"` // who sent it
	Guid string    `json:"-"`
	At   time.Time `json:"at"`
	Plan Plan      `json:"plan"`

	Told   bool   `json:"told"`   // ATC acknowledged it
	Active string `json:"active"` // take-off time
	Closed string `json:"closed"` // closing time
}

var reHHMM = regexp.MustCompile(`^([01]?\d|2[0-3])[:hH]([0-5]\d)$`)
