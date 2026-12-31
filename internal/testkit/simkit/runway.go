package simkit

// Park puts a stationary aircraft on the runway, d metres from the threshold and c
// from the centreline.
func (r *Rig) Park(id, typ string, d, c float64) func() {
	return func() { r.Put(id, typ, "", r.E.F.From(r.P.Rwy, -d, c), r.E.F.ElevFt+6, 0, 0) }
}

// Keep moves time forward while repeating these aircraft.
func (r *Rig) Keep(sec float64, l ...func()) {
	for ; sec > 0; sec-- {
		for _, f := range l {
			f()
		}
		r.Run(1)
	}
}

// Line puts the pilot's aircraft on the runway, at the threshold.
func (r *Rig) Line(d float64) {
	r.P.Rwy = "31"
	r.S.Own.Pos, r.S.Own.Q = r.E.F.From("31", -d, 0), nil
	r.Run(4)
}
