package atc

import (
	"fmt"
	"strings"

	"ogma/internal/domain/geo"
)

// Altimeter unit by aircraft. A type not listed is in hectopascals, except in
// Nevada.
var (
	inHgPlanes = strings.Fields("FA-18 EA-18 F-4 F-5 F-14 F-15 F-16 F-86 F-100 F-104 VSN_F A-4 A-10 AV8B AH-6 AH-64 OH-6 OH58 CH-47 UH- MH- SH- C-130 HERCULES P-47 P-51 TF-51 F4U T-45")
	mmHgPlanes = strings.Fields("MIG- SU- J-11 KA-50 MI-8 MI-24 YAK-52 LA-7 I-16")
)

func pressUnit(typ string) string {
	u := strings.ToUpper(typ)
	if strings.HasPrefix(u, "MIG-29G") { // German version
		return "hpa"
	}
	for _, x := range inHgPlanes {
		if strings.HasPrefix(u, x) {
			return "inhg"
		}
	}
	for _, x := range mmHgPlanes {
		if strings.HasPrefix(u, x) {
			return "mmhg"
		}
	}
	return ""
}

// press says a pressure in hectopascals in the aircraft's unit, then in the other.
// name and us name it in each unit.
func (e *Engine) press(name, us string, v float64) string {
	h, i := name+" "+hpa(v), fmt.Sprintf("%s %.2f", us, v/33.8639)
	switch {
	case e.InHg:
		return i
	case e.HPa:
		return h
	}
	unit := ""
	if e.Tr.Own != nil {
		unit = pressUnit(e.Tr.Own.Type)
	}
	if unit == "" && e.Us() {
		unit = "inhg"
	}
	switch unit {
	case "inhg":
		return i + ", " + h
	case "mmhg":
		return h + fmt.Sprintf(", %.0f millimeters", v/1.33322)
	}
	return h + ", " + i
}

// Phraseology by country. The engine writes ICAO phraseology everywhere; at
// American airfields, it is rewritten the FAA way.

// Us is true where people talk as in the United States.
func (e *Engine) Us() bool {
	z := geo.ZoneOf[e.F]
	return z != nil && z.Codes == "us" && !e.French
}
