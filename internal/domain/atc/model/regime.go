package model

import (
	"strings"
	"time"

	"ogma/internal/domain/nlu"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/station"
)

const (
	PhEnroute = "enroute"
)

var (
	reCAM  = phrase.RegexpMust(`\b(cam|oat|military|tactical|operational|operations air)\b`)
	reCAG  = phrase.RegexpMust(`\b(cag|gat|civil|civilian|general air traffic)\b`)
	reTac  = phrase.RegexpMust(`\b(tactical|tactic|tango|(cam|oat) t)\b`)
	reInst = phrase.RegexpMust(`\b(ifr|instrument|instruments|india|(cam|oat|cag|gat) i)\b`)
	reVis  = phrase.RegexpMust(`\b(vfr|visual|victor|(cam|oat|cag|gat) v)\b`)
)

// RegimeOf reads the requested regime and flight rules.
func RegimeOf(n string) (reg, rule string) {
	switch {
	case reCAG.MatchString(n) && !strings.Contains(n, "cancel cag") && !strings.Contains(n, "leaving cag"):
		reg = station.CAG
	case reCAM.MatchString(n):
		reg = station.CAM
	}
	switch {
	case reTac.MatchString(n) && reg != station.CAG:
		reg, rule = station.CAM, station.Tactical
	case reInst.MatchString(n):
		rule = station.Instrument
	case reVis.MatchString(n):
		rule = station.Visual
	}
	return
}

// XPDR tracks a pilot's transponder.
type XPDR struct {
	Ided  bool        // identified
	Wait  bool        // ident requested, not seen yet
	Next  *nlu.Parsed // request to resume after identification
	At    time.Time
	Tries int
	Check time.Time // check the displayed code after this time
}
