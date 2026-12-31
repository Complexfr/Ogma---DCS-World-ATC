package geo

import (
	"math"
)

// Vec is a local position in metres: X east, Y north.
type Vec struct{ X, Y float64 }

func (a Vec) Sub(b Vec) Vec { return Vec{a.X - b.X, a.Y - b.Y} }

func (a Vec) Add(b Vec) Vec { return Vec{a.X + b.X, a.Y + b.Y} }

func (a Vec) Mul(k float64) Vec { return Vec{a.X * k, a.Y * k} }

func (a Vec) Len() float64 { return math.Hypot(a.X, a.Y) }

func (a Vec) Dot(b Vec) float64 { return a.X*b.X + a.Y*b.Y }

func (a Vec) Hdg() float64 { return Norm360(math.Atan2(a.X, a.Y) / Rad) }
