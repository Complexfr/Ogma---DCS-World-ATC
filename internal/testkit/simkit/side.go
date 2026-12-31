package simkit

import (
	"ogma/internal/domain/geo"
)

func (r *Rig) Side(svc, s string) {
	r.T.Helper()
	r.on(geo.SideFreqs[r.E.F.Map][svc][0], s)
}
