package model

import (
	"fmt"
	"math/rand"
	"strings"
	"time"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/nlu"
)

const (
	AppILS   = "ils"
	AppRadar = "radar"
)

// IFR is the state of a pilot's instrument flight.
type IFR struct {
	On      bool
	Dest    *geo.Airfield
	Level   int    // requested altitude, in feet
	App     string // approach in progress: appILS, appRadar or ""
	Fix     bool   // final course given, waiting for "established"
	Est     bool   // established
	Talk    bool   // continuous guidance on final
	Hold    bool
	BadRB   int
	TalkAt  time.Time
	TalkMi  int
	Descent int // 0: level, 1: approaching the glidepath, 2: descending
	Dh      bool
	TurnHdg string
	Out     time.Time // missed approach: fly outbound until then
}

// destOf looks for the airfield named in the request, other than the one called.
func DestOf(n string, f *geo.Airfield) *geo.Airfield {
	for _, w := range strings.Fields(n) {
		if x := nlu.FieldKeys()[w]; x != nil && x != f && x.Map == f.Map {
			return x
		}
	}
	return nil
}

// anyDest also accepts the active airfield, for an aircraft already airborne.
func AnyDest(n string, f *geo.Airfield) *geo.Airfield {
	if d := DestOf(n, f); d != nil {
		return d
	}
	if strings.Contains(" "+n+" ", " "+nlu.Joined(f.Name)+" ") {
		return f
	}
	return nil
}

func NewSquawk() string {
	for {
		s := fmt.Sprintf("%d%d%d%d", 1+rand.Intn(6), rand.Intn(8), rand.Intn(8), rand.Intn(8))
		if !strings.HasSuffix(s, "00") {
			return s
		}
	}
}
