package main

import (
	"bytes"
	"compress/zlib"
	_ "embed"
	"encoding/json"
	"io"
	"math"
	"time"
)

// Relief des théâtres : point haut de chaque maille de 0,05 degré, arrondi vers
// le haut par pas de 40 m. Tiré des données publiques « Terrain Tiles » : DCS
// peut s'en écarter, d'où les marges.
//
//go:embed assets/relief.json
var reliefJSON []byte

type reliefMap struct {
	lat, lon float64
	w, h     int
	cell     []byte
}

const reliefStep, reliefUnit = 0.05, 40.0

var reliefs = func() map[string]*reliefMap {
	var raw map[string]struct {
		A, O float64
		W, H int
		Z    []byte
	}
	if err := json.Unmarshal(reliefJSON, &raw); err != nil {
		panic(err)
	}
	m := map[string]*reliefMap{}
	for k, r := range raw {
		z, err := zlib.NewReader(bytes.NewReader(r.Z))
		if err != nil {
			panic(err)
		}
		b, err := io.ReadAll(z)
		if err != nil || len(b) != r.W*r.H {
			panic("relief illisible : " + k)
		}
		m[k] = &reliefMap{r.A, r.O, r.W, r.H, b}
	}
	return m
}()

// at donne le point haut de la maille, en pieds.
func (r *reliefMap) at(lat, lon float64) (float64, bool) {
	i, j := int(math.Floor((lat-r.lat)/reliefStep)), int(math.Floor((lon-r.lon)/reliefStep))
	if i < 0 || j < 0 || i >= r.h || j >= r.w {
		return 0, false
	}
	return float64(r.cell[i*r.w+j]) * reliefUnit / ft, true
}

// high cherche le point haut dans un rectangle : de a à b mètres dans la
// direction hdg depuis p, sur wide mètres de chaque côté.
func (f *Airfield) high(p Vec, hdg, a, b, wide float64) (top float64, at Vec, ok bool) {
	r := reliefs[f.Map]
	if r == nil {
		return
	}
	const step = 1800.0
	u, v := dirVec(hdg), dirVec(hdg+90)
	n, m := int(math.Ceil((b-a)/step)), int(math.Ceil(2*wide/step))
	for i := 0; i <= n; i++ {
		for j := 0; j <= m; j++ {
			x := p.Add(u.Mul(a + (b-a)*float64(i)/math.Max(1, float64(n)))).Add(v.Mul(-wide + 2*wide*float64(j)/math.Max(1, float64(m))))
			lat, lon := f.Geo(x)
			h, in := r.at(lat, lon)
			if !in {
				return 0, Vec{}, false
			}
			if h > top || !ok {
				top, at, ok = h, x, true
			}
		}
	}
	return
}

// around cherche le point haut autour d'une position.
func (f *Airfield) around(p Vec, radius float64) (top float64, at Vec, ok bool) {
	r := reliefs[f.Map]
	if r == nil {
		return
	}
	const step = 2500.0
	for x := -radius; x <= radius; x += step {
		for y := -radius; y <= radius; y += step {
			if x*x+y*y > radius*radius {
				continue
			}
			q := p.Add(Vec{x, y})
			lat, lon := f.Geo(q)
			if h, in := r.at(lat, lon); in && (h > top || !ok) {
				top, at, ok = h, q, true
			}
		}
	}
	return
}

// clearFinal dit si le relief permet de guider vers une piste : autour des
// étapes du guidage, sous le plan de descente et au palier d'interception.
func (f *Airfield) clearFinal(rwy string) bool {
	hdg := norm360(f.RwyHdg(rwy) + 180)
	thr := f.From(rwy, 0, 0)
	if top, _, ok := f.high(thr, hdg, -2*nm, 14*nm, 10*nm); !ok || top+1000 > f.ElevFt+5000 {
		return false
	}
	if top, _, _ := f.high(thr, hdg, 6*nm, 11*nm, 2*nm); top+1000 > f.ElevFt+2000 {
		return false
	}
	for d := 3.0; d < 7; d++ {
		if top, _, _ := f.high(thr, hdg, d*nm, (d+1)*nm, 0.5*nm); top+300 > f.ElevFt+d*318+50 {
			return false
		}
	}
	return true
}

func up500(v float64) int { return int(math.Ceil(v/500) * 500) }

// mva relève une altitude de guidage au-dessus du relief de la prochaine étape.
func (e *Engine) mva(o *Track, hdg float64, base int) int {
	top, _, ok := e.F.high(o.Pos, hdg, -2*nm, 9*nm, 3*nm)
	if !ok {
		return base
	}
	return max(base, up500(top+1000))
}

// intercept est le palier donné pour rejoindre l'axe : 2000 pieds au-dessus du
// terrain, plus haut si le relief l'exige, toujours sous le plan de descente.
func (e *Engine) intercept(p *Pilot, o *Track) int {
	alt := e.vecFt(2000)
	d, _ := e.F.Rel(p.Rwy, o.Pos)
	if top, _, ok := e.F.high(o.Pos, e.F.RwyHdg(p.Rwy), 0, math.Max(d-6*nm, nm), 1.5*nm); ok {
		slope := int((e.F.ElevFt+d/nm*318-300)/500) * 500
		alt = max(alt, min(up500(top+1000), slope))
	}
	p.vecAlt = alt
	return alt
}

// above relève une altitude au-dessus du relief voisin d'un point.
func (e *Engine) above(p Vec, radius float64, base int) int {
	if top, _, ok := e.F.around(p, radius); ok {
		return max(base, up500(top+1000))
	}
	return base
}

// missedAlt est l'altitude de remise de gaz, du côté du circuit.
func (e *Engine) missedAlt(rwy string) int {
	c := e.F.Center().Add(dirVec(e.F.RwyHdg(rwy) + 90*float64(e.F.PatternSide(rwy))).Mul(5 * nm))
	return e.above(c, 5*nm, e.vecFt(3000))
}

// lowest est l'altitude minimale autour d'un avion, avec 1000 pieds de marge.
func (e *Engine) lowest(o *Track) int {
	low := e.vecFt(1000)
	if top, _, ok := e.F.around(o.Pos, 6*nm); ok && o.Pos.Sub(e.F.Center()).Len() > 6*nm {
		low = up500(top + 1000)
	}
	return low
}

// safeAlt répond à une question sur le relief.
func (e *Engine) safeAlt(p *Pilot) {
	pos, from := e.F.Center(), "of "+e.F.Name
	if o := e.track(p); o != nil && !o.Ground {
		pos, from = o.Pos, "of your position"
	}
	top, at, ok := e.F.around(pos, 25*nm)
	if !ok {
		e.say(p, "", "", "terrain information not available, own terrain separation")
		return
	}
	v := at.Sub(pos)
	e.say(p, "", "", "minimum safe altitude %s within 25 miles %s, highest ground %d feet, %s %s", e.safeLvl(up500(top+1000)), from, round(top, 100), miles(v.Len()), cardinal(v.Hdg()))
}

// lowAlert prévient un avion guidé ou aux instruments qui descend vers le relief.
func (e *Engine) lowAlert(p *Pilot, o *Track) {
	if o.Ground || o.GS < 80 || !p.Vector && !p.IFR.Fix && !(p.IFR.On && (p.Phase == phEnroute || p.Phase == phInbound || p.Phase == phDep)) {
		return
	}
	if o.Pos.Sub(e.F.Center()).Len() < 6*nm || p.IFR.Fix && e.onAxis(p, o, 1) {
		return // au départ ou en finale
	}
	top, _, ok := e.F.high(o.Pos, o.Trk, 0, o.GS*kt*60, 300)
	low := o.AltFt + math.Min(0, o.VS)*0.5
	if e.Now().Sub(p.lastAt) < 25*time.Second {
		low = o.AltFt // il est encore en train d'appliquer la dernière consigne
	}
	if v := float64(p.vecAlt) - 200; v > 0 && o.AltFt > v {
		low = math.Max(low, v) // une descente demandée s'arrête à l'altitude donnée
	}
	if !ok || low > top+300 || !e.once(p, "low", time.Minute) {
		return
	}
	e.say(p, "", "", "low altitude alert, check your altitude immediately, climb %s", e.safeLvl(up500(top+1000)))
}
