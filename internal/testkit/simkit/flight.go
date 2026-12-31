package simkit

import (
	"time"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/traffic"
)

func (r *Rig) Put(id, typ, side string, pos geo.Vec, ft0, gs, trk float64) {
	for i := 3; i >= 0; i-- {
		la, lo := r.E.F.Geo(pos.Add(geo.DirVec(trk).Mul(-gs * geo.Kt * float64(i))))
		o := traffic.Obs{ID: id, Type: typ, Side: side, Lat: la, Lon: lo, AltM: ft0 * geo.Ft, AGLm: 500}
		if gs < 30 {
			o.AGLm = 2
		}
		r.E.Tr.Put(o, r.Now.Add(-time.Duration(i)*time.Second))
	}
}
