package main

import (
	_ "embed"
	"encoding/json"
	"math"
	"strconv"
	"strings"
)

const (
	nm  = 1852.0
	ft  = 0.3048
	kt  = 1852.0 / 3600
	rad = math.Pi / 180
)

// Vec is a local position in metres: X east, Y north.
type Vec struct{ X, Y float64 }

func (a Vec) Sub(b Vec) Vec         { return Vec{a.X - b.X, a.Y - b.Y} }
func (a Vec) Add(b Vec) Vec         { return Vec{a.X + b.X, a.Y + b.Y} }
func (a Vec) Mul(k float64) Vec     { return Vec{a.X * k, a.Y * k} }
func (a Vec) Len() float64          { return math.Hypot(a.X, a.Y) }
func (a Vec) Dot(b Vec) float64     { return a.X*b.X + a.Y*b.Y }
func (a Vec) Hdg() float64          { return norm360(math.Atan2(a.X, a.Y) / rad) }
func dirVec(h float64) Vec          { return Vec{math.Sin(h * rad), math.Cos(h * rad)} }
func norm360(h float64) float64     { return math.Mod(math.Mod(h, 360)+360, 360) }
func angDiff(a, b float64) float64  { return math.Mod(math.Mod(a-b, 360)+540, 360) - 180 }
func clamp(v, a, b float64) float64 { return math.Max(a, math.Min(b, v)) }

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
	holdName     [2]string
	holdPos      [2]Vec
	Ways         []Way
	net          *taxiNet
	stops        []Stop // holding points marked in DCS
	Ils, Nav     map[string]string
	Strips       []*Airfield // the airfield's runways, main one first
	locals       []localProc // named visual departures and recoveries
	tailMax      float64     // allowed tailwind, local rule
	rough        bool        // runway placed to within a few hundred metres
	half         float64     // half-width used for "on the runway", in metres
}

func (a *Airfield) idx(rwy string) int {
	if rwy == a.RwyB {
		return 1
	}
	return 0
}

// HoldPos is the position of the holding point for take-off on a runway.
func (a *Airfield) HoldPos(rwy string) Vec { return a.holdPos[a.idx(rwy)] }

// HoldText names this holding point, when the chart gives it a name.
func (a *Airfield) HoldText(rwy string) string {
	if n := a.holdName[a.idx(rwy)]; n != "" {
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
	s := math.Sin(a.Lat * rad)
	w := 1 - 0.00669437999*s*s
	rn := 6378137 / math.Sqrt(w)
	rm := rn * (1 - 0.00669437999) / w
	return Vec{(lon - a.Lon) * rad * rn * math.Cos(a.Lat*rad), (lat - a.Lat) * rad * rm}
}

func (a *Airfield) Geo(v Vec) (lat, lon float64) {
	o := a.Local(a.Lat+1, a.Lon+1)
	return a.Lat + v.Y/o.Y, a.Lon + v.X/o.X
}

// Airfields taken from the charts published for DCS: facts only (coordinates,
// frequencies, names), checked against DCS positions.
//
//go:embed assets/airfields.json
var fieldsJSON []byte

var fields = func() []*Airfield {
	var raw []struct {
		M, N, F, U, L, O, Calm string
		I                      string
		A, B                   [2]float64
		R, Alt, H              []string
		E, V, G                float64
		S, C, X, Ap            int
		Hp                     map[string][2]float64
		P                      [][4]any
		W                      [][]any
		K                      []float64         // DCS parking
		St                     [][]any           // other runways: two thresholds, two names
		Il                     map[string]string // ILS per runway
		Na                     map[string]string // t: TACAN, v: VOR, n: NDB; ti, vi, ni: identifiers
		Mu                     int               // 1: thresholds not from charts, less accurate; 2: approximate position
	}
	if err := json.Unmarshal(fieldsJSON, &raw); err != nil {
		panic(err)
	}
	var l []*Airfield
	for _, r := range raw {
		a := &Airfield{Map: r.M, Name: r.N, Lat: r.A[0], Lon: r.A[1], ElevFt: r.E, MagVar: r.V, GridVar: r.G, RwyA: r.R[0], RwyB: r.R[1],
			ArrCalm: r.R[0], DepCalm: r.R[0], PatternSideA: r.S, BothLeft: r.H == nil, CircuitFt: r.C, MaxFt: r.X,
			VecA: strings.Contains(r.O, "A"), VecB: strings.Contains(r.O, "B")}
		for _, s := range []string{r.F, r.U, r.L} {
			if v, err := strconv.ParseFloat(s, 64); err == nil && v > 0 {
				a.Tower = append(a.Tower, v)
			}
		}
		if a.Tower == nil {
			a.Tower = []float64{122.8} // no ATC in DCS: common frequency
		}
		a.Flat = a.VecB // only the A runways of the Georgian coast have a single safe side
		end := a.Local(r.B[0], r.B[1])
		a.Course, a.Length = end.Hdg(), end.Len()
		if len(r.Calm) == 2 {
			pick := map[byte]string{'A': a.RwyA, 'B': a.RwyB}
			a.ArrCalm, a.DepCalm = pick[r.Calm[0]], pick[r.Calm[1]]
		}
		if len(r.Alt) == 2 {
			a.Alias = [2]string{r.Alt[0], r.Alt[1]}
		}
		side := float64(r.Ap)
		if side == 0 {
			side = 1
		}
		for i, rwy := range []string{a.RwyA, a.RwyB} {
			// No coordinates on the chart: at the runway edge, on the parking side.
			s := side
			if i == 1 {
				s = -s
			}
			a.holdPos[i] = a.From(rwy, -50, s*90)
			if len(r.H) == 2 {
				a.holdName[i] = r.H[i]
				if p, ok := r.Hp[r.H[i]]; ok {
					a.holdPos[i] = a.Local(p[0], p[1])
				}
			}
		}
		a.Parking = a.From(a.RwyA, -a.Length*0.75, side*290)
		if len(r.K) == 2 {
			a.Parking = a.Local(r.K[0], r.K[1])
		}
		if a.half = 40; r.Mu == 1 {
			a.half = 70
		}
		a.rough = r.Mu == 2
		a.placeHolds(r.H == nil && len(r.K) == 2)
		for _, p := range r.P {
			key := p[0].(string)
			w := strings.Fields(key)
			for i := range w {
				w[i] = strings.ToUpper(w[i][:1]) + w[i][1:]
			}
			a.Points = append(a.Points, Point{strings.Join(w, " "), key, a.Local(p[1].(float64), p[2].(float64)), p[3].(string)})
		}
		for _, w := range r.W {
			way := Way{Name: w[0].(string)}
			for _, p := range w[1:] {
				xy := p.([]any)
				way.Pts = append(way.Pts, Vec{xy[0].(float64), xy[1].(float64)})
			}
			a.Ways = append(a.Ways, way)
		}
		a.net = buildNet(a.Ways, a)
		if r.O == "" { // airfields not taken from a chart: the terrain decides
			a.VecA, a.VecB = a.clearFinal(a.RwyA), a.clearFinal(a.RwyB)
			a.Flat = a.VecA && a.VecB
		}
		a.Ils, a.Nav = r.Il, r.Na
		a.Strips = []*Airfield{a}
		for _, s := range r.St {
			a.Strips = append(a.Strips, a.strip(s))
		}
		for _, s := range a.Strips[1:] {
			s.Strips = a.Strips
		}
		for _, s := range a.Strips {
			s.useChart(a.Strips)
		}
		l = append(l, a)
	}
	return l
}()

// strip builds another runway of the same airfield: same name, frequencies and
// altitudes, different axis.
func (a *Airfield) strip(s []any) *Airfield {
	n := func(i int) float64 { return s[i].(float64) }
	b := *a
	b.Lat, b.Lon, b.RwyA, b.RwyB, b.Alias = n(0), n(1), s[4].(string), s[5].(string), [2]string{}
	b.ArrCalm, b.DepCalm = b.RwyA, b.RwyA
	end := b.Local(n(2), n(3))
	b.Course, b.Length = end.Hdg(), end.Len()
	b.Parking = b.Local(a.Geo(a.Parking))
	b.Points = nil
	for _, p := range a.Points {
		p.Pos = b.Local(a.Geo(p.Pos))
		b.Points = append(b.Points, p)
	}
	b.placeHolds(true)
	b.VecA, b.VecB = b.clearFinal(b.RwyA), b.clearFinal(b.RwyB)
	b.Flat = b.VecA && b.VecB
	return &b
}

// placeHolds puts the holding points at the runway edge, on the parking side.
func (a *Airfield) placeHolds(ok bool) {
	if !ok {
		return
	}
	_, c := a.Rel(a.RwyA, a.Parking)
	s := math.Copysign(90, c)
	a.holdPos = [2]Vec{a.From(a.RwyA, -50, s), a.From(a.RwyB, -50, -s)}
}

// main is the airfield as it appears in the list, whatever the runway.
func (a *Airfield) main() *Airfield {
	if len(a.Strips) == 0 {
		return a
	}
	return a.Strips[0]
}

// stripOf returns the airfield's runway with this name, or nil.
func (a *Airfield) stripOf(rwy string) *Airfield {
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

// crosses tells whether two runways of the same airfield intersect.
func (a *Airfield) crosses(b *Airfield) bool {
	p := func(v Vec) (float64, float64) { return a.Rel(a.RwyB, a.Local(b.Geo(v))) }
	d1, c1 := p(Vec{})
	d2, c2 := p(dirVec(b.Course).Mul(b.Length))
	if c1*c2 >= 0 {
		return false
	}
	d := d1 + (d2-d1)*c1/(c1-c2)
	return -d > -60 && -d < a.Length+60
}

func fieldNamed(m, name string) *Airfield {
	for _, f := range fields {
		if f.Name == name && (m == "" || f.Map == m) {
			return f
		}
	}
	return nil
}

var batumi = fieldNamed("Caucase", "Batumi")

// nearest returns the airfield nearest to a position, and its distance.
func nearest(lat, lon float64) (*Airfield, float64) { return nearestMap(lat, lon, "", "") }

// Rel expresses a position in a runway's frame: d = distance before the threshold
// (positive on approach), c = lateral offset (positive right of the centreline).
func (a *Airfield) Rel(rwy string, p Vec) (d, c float64) {
	u := dirVec(a.Course)
	along, right := p.Dot(u), p.Dot(dirVec(a.Course+90))
	if rwy == a.RwyA {
		return -along, right
	}
	return along - a.Length, -right
}

func (a *Airfield) From(rwy string, d, c float64) Vec {
	u, r := dirVec(a.Course), dirVec(a.Course+90)
	if rwy == a.RwyA {
		return u.Mul(-d).Add(r.Mul(c))
	}
	return u.Mul(a.Length + d).Add(r.Mul(-c))
}

func (a *Airfield) RwyHdg(rwy string) float64 {
	if rwy == a.RwyA {
		return a.Course
	}
	return norm360(a.Course + 180)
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

func (a *Airfield) Center() Vec { return dirVec(a.Course).Mul(a.Length / 2) }

func sideWord(s int) string {
	if s < 0 {
		return "left"
	}
	return "right"
}
