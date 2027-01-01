package model

import "ogma/internal/domain/aircraft"

// ModesOf gives the transponder modes of an aircraft, and whether SRS reads its settings in
// the cockpit. Unknown type: mode 3 only, the most common.
func ModesOf(typ string) (modes string, read bool) {
	t := aircraft.Of(typ)
	return t.Transponder, t.Srs
}
