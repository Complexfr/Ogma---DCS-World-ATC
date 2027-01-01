// Package geo knows the ground: maps, airfields, runways, taxiways, terrain, zones.
package geo

import (
	"math"
	"strings"

	"ogma/internal/config"
)

const (
	Nm  = 1852.0
	Ft  = 0.3048
	Kt  = 1852.0 / 3600
	Rad = math.Pi / 180

	StdHpa  = 1013.25 // standard pressure
	FtHpa   = 27.3    // height of 1 hPa near the ground, in feet
	HpaInHg = 33.8639 // 1 inch of mercury, in hPa
	HpaMmHg = 1.33322 // 1 millimetre of mercury, in hPa
	GlideFt = 318.0   // height of a 3 degree slope for each nautical mile, in feet
)

func DirVec(h float64) Vec { return Vec{math.Sin(h * Rad), math.Cos(h * Rad)} }

func Norm360(h float64) float64 { return math.Mod(math.Mod(h, 360)+360, 360) }

func AngDiff(a, b float64) float64 { return math.Mod(math.Mod(a-b, 360)+540, 360) - 180 }

func Clamp(v, a, b float64) float64 { return math.Max(a, math.Min(b, v)) }

// Point is a visual reporting point.
type Point struct {
	Name string // as displayed
	Key  string // in lower case
	Pos  Vec
	Rwy  string // "A" or "B": only for this runway; "": all; "-": exit only
}

// Airfield describes a single-runway airfield.
type Airfield struct {
	Map, Name    string
	Tower        []float64 // tower frequencies, in MHz: VHF, UHF, FM
	Lat, Lon     float64   // local origin: threshold of runway A
	ElevFt       float64
	MagVar       float64 // true heading minus DCS magnetic heading, convergence included
	GridVar      float64 // direction in the DCS grid minus magnetic heading
	RwyA, RwyB   string  // A: threshold at the origin; B: opposite threshold
	Alias        [2]string
	Course       float64 // true heading of runway A
	Length       float64
	ArrCalm      string // landing runway in light wind
	DepCalm      string // take-off runway in light wind
	VecA, VecB   bool   // radar vectoring is safe towards this runway
	Flat         bool   // flat land: vectoring and turns safe on all sides
	PatternSideA int    // +1: right-hand pattern for runway A
	BothLeft     bool   // left-hand pattern in both directions
	CircuitFt    int
	MaxFt        int // maximum altitude on arrival
	Points       []Point
	Parking      Vec
	HoldName     [2]string
	holdPos      [2]Vec
	Ways         []Way
	net          *taxiNet
	stops        []Stop // holding points marked in DCS
	Ils, Nav     map[string]string
	Transition   [2]int      // published transition altitude (feet) and level, if not those of the country
	Strips       []*Airfield // the airfield's runways, main one first
	Locals       []LocalProc // named visual departures and recoveries
	TailMax      float64     // allowed tailwind, local rule
	Rough        bool        // runway placed to within a few hundred metres
	Half         float64     // half-width used for "on the runway", in metres
}

func (a *Airfield) Idx(rwy string) int {
	if rwy == a.RwyB {
		return 1
	}
	return 0
}

// HoldPos is the position of the holding point for take-off on a runway.
func (a *Airfield) HoldPos(rwy string) Vec { return a.holdPos[a.Idx(rwy)] }

// HoldText names this holding point, when the chart gives it a name.
func (a *Airfield) HoldText(rwy string) string {
	if n := a.HoldName[a.Idx(rwy)]; n != "" {
		return "holding point " + n + ", runway " + rwy
	}
	return "holding point runway " + rwy
}

// Runway recognises a runway said by the pilot: DCS name or chart name, with or
// without the zero, with or without "left" or "right".
func (a *Airfield) Runway(s string) string {
	n := func(x string) string { return strings.TrimLeft(strings.TrimRight(x, "LRC"), "0") }
	side := strings.TrimLeft(s, "0123456789")
	if own := strings.TrimLeft(a.RwyA, "0123456789"); side != "" && own != "" && len(a.Strips) > 1 {
		for _, r := range []string{a.RwyA, a.RwyB} {
			if n(r) == n(s) && !strings.HasSuffix(r, side) {
				return "" // the other parallel runway
			}
		}
		for i, r := range a.Alias { // chart name, with its side
			if n(r) == n(s) && !strings.HasSuffix(r, side) && r != strings.TrimRight(r, "LRC") {
				return ""
			}
			if r == s {
				return []string{a.RwyA, a.RwyB}[i]
			}
		}
	}
	switch s = n(s); s {
	case n(a.RwyA):
		return a.RwyA
	case n(a.RwyB):
		return a.RwyB
	case "":
		return ""
	case n(a.Alias[0]):
		return a.RwyA
	case n(a.Alias[1]):
		return a.RwyB
	}
	return ""
}

// CanVector tells whether radar vectoring to a runway is safe.
func (a *Airfield) CanVector(rwy string) bool {
	return rwy == a.RwyA && a.VecA || rwy == a.RwyB && a.VecB
}

// Allowed tells whether a point serves as an entry for a runway.
func (a *Airfield) Allowed(p Point, rwy string) bool {
	return p.Rwy == "" || p.Rwy == "A" && rwy == a.RwyA || p.Rwy == "B" && rwy == a.RwyB
}

func (a *Airfield) Point(key string) *Point {
	for i := range a.Points {
		if a.Points[i].Key == key {
			return &a.Points[i]
		}
	}
	return nil
}

func (a *Airfield) Local(lat, lon float64) Vec {
	// WGS84 radii of curvature at the airfield's latitude.
	s := math.Sin(a.Lat * Rad)
	w := 1 - 0.00669437999*s*s
	rn := 6378137 / math.Sqrt(w)
	rm := rn * (1 - 0.00669437999) / w
	return Vec{(lon - a.Lon) * Rad * rn * math.Cos(a.Lat*Rad), (lat - a.Lat) * Rad * rm}
}

func (a *Airfield) Geo(v Vec) (lat, lon float64) {
	o := a.Local(a.Lat+1, a.Lon+1)
	return a.Lat + v.Y/o.Y, a.Lon + v.X/o.X
}

// Main is the airfield as it appears in the list, whatever the runway.
func (a *Airfield) Main() *Airfield {
	if len(a.Strips) == 0 {
		return a
	}
	return a.Strips[0]
}

// StripOf returns the airfield's runway with this name, or nil.
func (a *Airfield) StripOf(rwy string) *Airfield {
	if rwy == "" {
		return nil
	}
	for _, s := range a.Strips {
		if s.RwyA == rwy || s.RwyB == rwy {
			return s
		}
	}
	for _, s := range a.Strips {
		if s.Runway(rwy) != "" {
			return s
		}
	}
	return nil
}

// Crosses tells whether two runways of the same airfield intersect.
func (a *Airfield) Crosses(b *Airfield) bool {
	p := func(v Vec) (float64, float64) { return a.Rel(a.RwyB, a.Local(b.Geo(v))) }
	d1, c1 := p(Vec{})
	d2, c2 := p(DirVec(b.Course).Mul(b.Length))
	if c1*c2 >= 0 {
		return false
	}
	d := d1 + (d2-d1)*c1/(c1-c2)
	return -d > -60 && -d < a.Length+60
}

func FieldNamed(m, name string) *Airfield {
	for _, f := range Fields {
		if f.Name == name && (m == "" || f.Map == m) {
			return f
		}
	}
	return nil
}

var Batumi = FieldNamed("Caucase", "Batumi")

// nearest returns the airfield nearest to a position, and its distance.
func nearest(lat, lon float64) (*Airfield, float64) { return NearestMap(lat, lon, "", "") }

// Rel expresses a position in a runway's frame: d = distance before the threshold
// (positive on approach), c = lateral offset (positive right of the centreline).
func (a *Airfield) Rel(rwy string, p Vec) (d, c float64) {
	u := DirVec(a.Course)
	along, right := p.Dot(u), p.Dot(DirVec(a.Course+90))
	if rwy == a.RwyA {
		return -along, right
	}
	return along - a.Length, -right
}

func (a *Airfield) From(rwy string, d, c float64) Vec {
	u, r := DirVec(a.Course), DirVec(a.Course+90)
	if rwy == a.RwyA {
		return u.Mul(-d).Add(r.Mul(c))
	}
	return u.Mul(a.Length + d).Add(r.Mul(-c))
}

func (a *Airfield) RwyHdg(rwy string) float64 {
	if rwy == a.RwyA {
		return a.Course
	}
	return Norm360(a.Course + 180)
}

func (a *Airfield) Other(rwy string) string {
	if rwy == a.RwyA {
		return a.RwyB
	}
	return a.RwyA
}

func (a *Airfield) PatternSide(rwy string) int {
	if rwy == a.RwyA || a.BothLeft {
		return a.PatternSideA
	}
	return -a.PatternSideA
}

// CircuitBoth tells whether the runway can be joined from both sides: never from
// the side opposite the pattern when the chart imposes a side because of terrain.
func (a *Airfield) CircuitBoth(rwy string) bool { return a.BothLeft || a.Flat || a.CanVector(rwy) }

func (a *Airfield) Center() Vec { return DirVec(a.Course).Mul(a.Length / 2) }

func SideWord(s int) string {
	if s < 0 {
		return "left"
	}
	return "right"
}

// ILS is the frequency of a runway, or "".
func (a *Airfield) ILS(rwy string) string {
	return a.Ils[rwy]
}

type LocalProc struct {
	Name, Way string // Way: runway direction, "21"
	Rec       bool
	Report    string // point to report, for a recovery
	Text      string
	Alts      []string
}

func (a *Airfield) LocalFor(name string, rec bool, rwy string) *LocalProc {
	for i := range a.Locals {
		if p := &a.Locals[i]; p.Rec == rec && (name == "" || p.Name == name) && strings.HasPrefix(rwy, p.Way) {
			return p
		}
	}
	return nil
}

func (a *Airfield) LocalNames(rec bool, rwy string) string {
	var l []string
	for _, p := range a.Locals {
		if p.Rec == rec && strings.HasPrefix(rwy, p.Way) {
			l = append(l, p.Name)
		}
	}
	if len(l) == 0 {
		return ""
	}
	return strings.Join(l, " or ")
}

// CalmTail: tailwind allowed before changing runway.
func (a *Airfield) CalmTail(d float64) float64 { return math.Max(d, a.TailMax) }

const (
	EarthRad = 8495000.0 // metres, with refraction
)

type LatLon struct{ Lat, Lon float64 }

func (a *Airfield) RunwayNames() (l []string) {
	for _, s := range a.Strips {
		l = append(l, s.RwyA, s.RwyB)
	}
	return
}

// CalcTA: at least 5000 feet, 3000 above the airfield (ICAO minimum) and 2000
// above the terrain within 12 miles, rounded up to the next thousand.
func (f *Airfield) CalcTA() int {
	v := math.Max(5000, f.ElevFt+3000)
	if top, _, ok := f.Around(f.Center(), config.Terrain.TransitionRadius); ok {
		v = math.Max(v, top+2000)
	}
	return min(18000, int(math.Ceil(v/1000))*1000)
}
