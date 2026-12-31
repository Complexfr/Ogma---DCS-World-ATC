package tactical

import (
	"fmt"

	"ogma/internal/domain/atc/desk"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
)

// Sam is a site: neighbouring launchers of the same system count as one.
type Sam struct {
	Name  string
	Pos   geo.Vec
	Reach float64 // metres
	id    string
}

func (s Sam) text(e *desk.State) string {
	v := s.Pos.Sub(e.Tr.Own.Pos)
	return fmt.Sprintf("%s bears %s, %s, threat range %s", s.Name, e.Mag(v.Hdg()), phrase.Miles(v.Len()), phrase.Miles(s.Reach))
}
