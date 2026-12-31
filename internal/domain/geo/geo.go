// Package geo knows the ground: maps, airfields, runways, taxiways, terrain, zones.
package geo

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	"ogma/assets"
	"ogma/internal/domain/station"
)

const (
	Nm  = 1852.0
	Ft  = 0.3048
	Kt  = 1852.0 / 3600
	Rad = math.Pi / 180
)

// Vec is a local position in metres: X east, Y north.
type Vec struct{ X, Y float64 }

func (a Vec) Sub(b Vec) Vec         { return Vec{a.X - b.X, a.Y - b.Y} }
func (a Vec) Add(b Vec) Vec         { return Vec{a.X + b.X, a.Y + b.Y} }
func (a Vec) Mul(k float64) Vec     { return Vec{a.X * k, a.Y * k} }
func (a Vec) Len() float64          { return math.Hypot(a.X, a.Y) }
func (a Vec) Dot(b Vec) float64     { return a.X*b.X + a.Y*b.Y }
func (a Vec) Hdg() float64          { return Norm360(math.Atan2(a.X, a.Y) / Rad) }
func DirVec(h float64) Vec          { return Vec{math.Sin(h * Rad), math.Cos(h * Rad)} }
func Norm360(h float64) float64     { return math.Mod(math.Mod(h, 360)+360, 360) }
func AngDiff(a, b float64) float64  { return math.Mod(math.Mod(a-b, 360)+540, 360) - 180 }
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

var Fields = func() []*Airfield {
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
	if err := json.Unmarshal(assets.Airfields, &raw); err != nil {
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
				a.HoldName[i] = r.H[i]
				if p, ok := r.Hp[r.H[i]]; ok {
					a.holdPos[i] = a.Local(p[0], p[1])
				}
			}
		}
		a.Parking = a.From(a.RwyA, -a.Length*0.75, side*290)
		if len(r.K) == 2 {
			a.Parking = a.Local(r.K[0], r.K[1])
		}
		if a.Half = 40; r.Mu == 1 {
			a.Half = 70
		}
		a.Rough = r.Mu == 2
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

// ATIS: recorded airfield message, played in a loop when a radio is tuned to its
// frequency. The letter changes when conditions change.

// Airfield ATIS: tower + 0.6 MHz, Ogma's choice.
const atisShift = 0.6

func (a *Airfield) AtisFreqs() []float64 {
	var l []float64
	for _, f := range a.Tower {
		f += atisShift
		if math.Abs(f-121.5) < 0.05 || math.Abs(f-243) < 0.05 {
			f += 0.1
		}
		l = append(l, math.Round(f*1000)/1000)
	}
	return l
}

var guardFreqs = []float64{121.5, 243}

func init() {
	for _, m := range SideFreqs {
		m[station.Guard] = guardFreqs
	}
}

// Instrument flight: clearance, departure, arrival, holding, ILS approach or radar
// approach down to the threshold, missed approach. ICAO phraseology, precision
// guidance following military practice.

// ils gives the ILS frequency by runway in the Caucasus. Elsewhere, it comes from
// the DCS beacons, stored with the airfields.
var ils = map[string]string{
	"Batumi 13": "110.3", "Kobuleti 07": "111.5", "Senaki 09": "108.9", "Kutaisi 07": "109.75", "Vaziani 13": "108.75", "Vaziani 31": "108.75",
	"Tbilisi 13R": "110.3", "Tbilisi 31L": "108.9", "Mineralnye Vody 12": "111.7", "Mineralnye Vody 30": "109.3", "Nalchik 24": "110.5", "Beslan 10": "110.5", "Sochi 06": "111.1",
}

func (a *Airfield) ILS(rwy string) string {
	if f := a.Ils[rwy]; f != "" || a.Map != "Caucase" {
		return f
	}
	return ils[a.Name+" "+rwy]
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

// NavText summarises the airfield's beacons.
func (f *Airfield) NavText() string {
	var l []string
	for _, k := range [][2]string{{"t", "TACAN "}, {"v", "VOR "}, {"n", "NDB "}} {
		if v := f.Nav[k[0]]; v != "" {
			l = append(l, k[1]+v)
		}
	}
	return strings.Join(l, "   ")
}

// Freqs returns the frequencies of a position, in MHz: VHF, UHF, then FM.
func (a *Airfield) Freqs(svc string) []float64 {
	var l []float64
	for _, f := range a.Tower {
		f += station.Shift[svc]
		if math.Abs(f-121.5) < 0.05 || math.Abs(f-243) < 0.05 {
			f += 0.1 // never on a guard frequency
		}
		l = append(l, math.Round(f*1000)/1000)
	}
	return l
}

// FreqText returns the main frequency, as said on the radio.
func (a *Airfield) FreqText(svc string) string {
	s := strings.TrimRight(fmt.Sprintf("%.3f", a.Freqs(svc)[0]), "0")
	if strings.HasSuffix(s, ".") {
		s += "0"
	}
	return s
}

const (
	EarthRad = 8495000.0 // metres, with refraction
)

type LatLon struct{ Lat, Lon float64 }

// SideFreqs: frequencies chosen by Ogma, clear of the others on each theatre.
var SideFreqs = func() map[string]map[string][]float64 {
	m := map[string]map[string][]float64{}
	for _, z := range Zones {
		if z.Old || m[z.Map] != nil {
			continue
		}
		m[z.Map] = map[string][]float64{}
		for i, svc := range station.Sides {
			d := float64(i) * 0.5
			m[z.Map][svc] = []float64{pickFreq(z.Map, 141.05+d), pickFreq(z.Map, 265.05+d)}
		}
	}
	return m
}()

// Airfields with several runways: Ogma uses only one at a time, chosen by the
// pilot, the setting or the wind.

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
	if top, _, ok := f.Around(f.Center(), 12*Nm); ok {
		v = math.Max(v, top+2000)
	}
	return min(18000, int(math.Ceil(v/1000))*1000)
}
