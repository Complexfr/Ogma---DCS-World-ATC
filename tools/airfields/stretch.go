package main

import (
	"math"

	"ogma/internal/domain/geo"
)

// stretch is a runway between two ends. name is that of DCS, for one of the two directions.
type stretch struct {
	name string
	a, b [2]float64
}

func (s stretch) vector() geo.Vec {
	o := geo.Airfield{Lat: s.a[0], Lon: s.a[1]}
	return o.Local(s.b[0], s.b[1])
}

func (s stretch) length() float64 { return s.vector().Len() }

// numbers gives the numbers of the two ends: those of DCS if they fit the heading within 30
// degrees, otherwise those of the magnetic heading.
func (s stretch) numbers(magVar float64) (a, b int) {
	hdg := geo.Norm360(s.vector().Hdg() - magVar)
	a = (int(math.Round(hdg/10))+35)%36 + 1
	if n := number(s.name); n >= 1 && n <= 36 {
		switch turn := math.Abs(geo.AngDiff(float64(n)*10, hdg)); {
		case turn <= 30:
			a = n
		case turn >= 150:
			a = (n+17)%36 + 1
		}
	}
	return a, (a+17)%36 + 1
}

// gap compares a measured runway with one of Ogma, whatever the direction: the distance between
// the axes, and the largest distance between the ends, in metres.
func (s stretch) gap(f *geo.Airfield) (off, ends float64) {
	p, q := f.Local(s.a[0], s.a[1]), f.Local(s.b[0], s.b[1])
	if p.Sub(q).Dot(geo.DirVec(f.Course)) > 0 {
		p, q = q, p
	}
	_, c1 := f.Rel(f.RwyA, p)
	_, c2 := f.Rel(f.RwyA, q)
	far := geo.DirVec(f.Course).Mul(f.Length)
	return max(math.Abs(c1), math.Abs(c2)), max(p.Len(), q.Sub(far).Len())
}
