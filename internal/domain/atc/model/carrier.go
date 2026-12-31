package model

import (
	"regexp"
	"time"
)

type Boat struct {
	Pass   Pass // pass in progress, for the LSO's grade
	Case   int
	Phase  string
	Angels int
	Push   time.Time
	Said   int // last mile called
}

var (
	ReCarrier = regexp.MustCompile(`(?i)cvn|stennis|forrestal|tarawa|^lha|kuznec|kuznet|1143|invincible|hermes|essex|^cv_`)
)
