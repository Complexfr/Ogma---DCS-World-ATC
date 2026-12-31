package mission

import (
	"math"

	"ogma/internal/domain/geo"
)

type mizMap struct {
	Theatre string               `json:"theatre"`
	Proj    [4]float64           `json:"proj"`
	Air     map[string]*mizField `json:"air"`
	IDs     []int                `json:"ids"`
}

// project converts latitude and longitude to DCS coordinates, a transverse
// Mercator projection specific to each map.
func (m *mizMap) project(lat, lon float64) (x, y float64) {
	const a, e2 = 6378137.0, 0.0066943799901413165
	const ep = e2 / (1 - e2)
	k0, f := m.Proj[3], lat*geo.Rad
	s, c, t := math.Sin(f), math.Cos(f), math.Tan(f)
	n := a / math.Sqrt(1-e2*s*s)
	T, C, A := t*t, ep*c*c, (lon-m.Proj[0])*geo.Rad*c
	M := a * ((1-e2/4-3*e2*e2/64-5*e2*e2*e2/256)*f - (3*e2/8+3*e2*e2/32+45*e2*e2*e2/1024)*math.Sin(2*f) +
		(15*e2*e2/256+45*e2*e2*e2/1024)*math.Sin(4*f) - 35*e2*e2*e2/3072*math.Sin(6*f))
	y = m.Proj[1] + k0*n*(A+(1-T+C)*A*A*A/6+(5-18*T+T*T+72*C-58*ep)*math.Pow(A, 5)/120)
	x = m.Proj[2] + k0*(M+n*t*(A*A/2+(5-T+9*C+4*C*C)*math.Pow(A, 4)/24+(61-58*T+T*T+600*C-330*ep)*math.Pow(A, 6)/720))
	return
}
