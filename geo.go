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

// Vec est une position locale en mètres : X vers l'est, Y vers le nord.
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

// Point est un point de report à vue.
type Point struct {
	Name string // tel qu'affiché
	Key  string // en minuscules
	Pos  Vec
	Rwy  string // "A" ou "B" : réservé à cette piste ; "" : toutes ; "-" : sortie seulement
}

// Airfield décrit un terrain à piste unique.
type Airfield struct {
	Map, Name    string
	Tower        []float64 // fréquences de la tour, en MHz : VHF, UHF, FM
	Lat, Lon     float64   // origine locale : seuil de la piste A
	ElevFt       float64
	MagVar       float64 // cap vrai moins cap magnétique DCS, convergence comprise
	GridVar      float64 // direction dans la grille DCS moins cap magnétique
	RwyA, RwyB   string  // A : seuil à l'origine ; B : seuil opposé
	Alias        [2]string
	Course       float64 // cap vrai de la piste A
	Length       float64
	ArrCalm      string // piste d'atterrissage par vent faible
	DepCalm      string // piste de décollage par vent faible
	VecA, VecB   bool   // le guidage radar est sûr vers cette piste
	Flat         bool   // plaine : guidage et virages sûrs de tous les côtés
	PatternSideA int    // +1 : circuit à droite pour la piste A
	BothLeft     bool   // circuit à gauche dans les deux sens
	CircuitFt    int
	MaxFt        int // altitude maximale à l'arrivée
	Points       []Point
	Parking      Vec
	holdName     [2]string
	holdPos      [2]Vec
	Ways         []Way
	net          *taxiNet
	stops        []Stop // points d'arrêt marqués dans DCS
	Ils, Nav     map[string]string
	Strips       []*Airfield // pistes du terrain, la principale d'abord
	locals       []localProc // départs et retours à vue nommés
	tailMax      float64     // vent arrière admis, règle locale
	rough        bool        // piste placée à quelques centaines de mètres près
	half         float64     // demi-largeur retenue pour « sur la piste », en mètres
}

func (a *Airfield) idx(rwy string) int {
	if rwy == a.RwyB {
		return 1
	}
	return 0
}

// HoldPos est la position du point d'arrêt pour décoller sur une piste.
func (a *Airfield) HoldPos(rwy string) Vec { return a.holdPos[a.idx(rwy)] }

// HoldText nomme ce point d'arrêt, quand la carte lui donne un nom.
func (a *Airfield) HoldText(rwy string) string {
	if n := a.holdName[a.idx(rwy)]; n != "" {
		return "holding point " + n + ", runway " + rwy
	}
	return "holding point runway " + rwy
}

// Runway reconnaît une piste dite par le pilote : nom DCS ou nom de la carte,
// avec ou sans zéro, avec ou sans "left" ou "right".
func (a *Airfield) Runway(s string) string {
	n := func(x string) string { return strings.TrimLeft(strings.TrimRight(x, "LRC"), "0") }
	side := strings.TrimLeft(s, "0123456789")
	if own := strings.TrimLeft(a.RwyA, "0123456789"); side != "" && own != "" && len(a.Strips) > 1 {
		for _, r := range []string{a.RwyA, a.RwyB} {
			if n(r) == n(s) && !strings.HasSuffix(r, side) {
				return "" // l'autre piste parallèle
			}
		}
		for i, r := range a.Alias { // nom de la carte, avec son côté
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

// CanVector dit si le guidage radar vers une piste est sûr.
func (a *Airfield) CanVector(rwy string) bool {
	return rwy == a.RwyA && a.VecA || rwy == a.RwyB && a.VecB
}

// Allowed dit si un point sert d'entrée pour une piste.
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
	// Rayons de courbure WGS84 à la latitude du terrain.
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

// Terrains relevés sur les cartes publiées pour DCS : uniquement des faits
// (coordonnées, fréquences, noms), vérifiés avec les positions de DCS.
//
//go:embed assets/terrains.json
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
		K                      []float64         // parking de DCS
		St                     [][]any           // autres pistes : deux seuils, deux noms
		Il                     map[string]string // ILS par piste
		Na                     map[string]string // t : TACAN, v : VOR, n : NDB ; ti, vi, ni : indicatifs
		Mu                     int               // 1 : seuils hors cartes, moins précis ; 2 : position approchée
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
			a.Tower = []float64{122.8} // aucun ATC dans DCS : fréquence commune
		}
		a.Flat = a.VecB // seules les pistes A de la côte géorgienne n'ont qu'un côté sûr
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
			// Sans coordonnée sur la carte : au bord de la piste, côté parking.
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
		if r.O == "" { // terrains non relevés sur carte : le relief décide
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

// strip construit une autre piste du même terrain : mêmes nom, fréquences et
// altitudes, axe différent.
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

// placeHolds met les points d'arrêt au bord de la piste, du côté du parking.
func (a *Airfield) placeHolds(ok bool) {
	if !ok {
		return
	}
	_, c := a.Rel(a.RwyA, a.Parking)
	s := math.Copysign(90, c)
	a.holdPos = [2]Vec{a.From(a.RwyA, -50, s), a.From(a.RwyB, -50, -s)}
}

// main est le terrain tel qu'il figure dans la liste, quelle que soit la piste.
func (a *Airfield) main() *Airfield {
	if len(a.Strips) == 0 {
		return a
	}
	return a.Strips[0]
}

// stripOf renvoie la piste du terrain qui porte ce nom, ou nil.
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

// crosses dit si deux pistes du même terrain se coupent.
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

// nearest renvoie le terrain le plus proche d'une position, et sa distance.
func nearest(lat, lon float64) (*Airfield, float64) { return nearestMap(lat, lon, "", "") }

// Rel exprime une position dans le repère d'une piste : d = distance avant le
// seuil (positive en approche), c = écart latéral (positif à droite de l'axe).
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

// CircuitBoth dit si l'on peut rejoindre des deux côtés de la piste : jamais du
// côté opposé au circuit quand la carte impose un côté à cause du relief.
func (a *Airfield) CircuitBoth(rwy string) bool { return a.BothLeft || a.Flat || a.CanVector(rwy) }

func (a *Airfield) Center() Vec { return dirVec(a.Course).Mul(a.Length / 2) }

func sideWord(s int) string {
	if s < 0 {
		return "left"
	}
	return "right"
}
