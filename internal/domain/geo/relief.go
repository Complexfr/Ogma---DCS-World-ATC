package geo

import (
	"bytes"
	"compress/zlib"
	"encoding/json"
	"io"
	"math"

	"ogma/assets"
	"ogma/internal/config"
)

const ReliefStep, reliefUnit = 0.05, 40.0

var Reliefs = func() map[string]*ReliefMap {
	var raw map[string]struct {
		A, O float64
		W, H int
		Z    []byte
	}
	if err := json.Unmarshal(assets.Relief, &raw); err != nil {
		panic(err)
	}
	m := map[string]*ReliefMap{}
	for k, r := range raw {
		z, err := zlib.NewReader(bytes.NewReader(r.Z))
		if err != nil {
			panic(err)
		}
		b, err := io.ReadAll(z)
		if err != nil || len(b) != r.W*r.H {
			panic("relief illisible : " + k)
		}
		m[k] = &ReliefMap{r.A, r.O, r.W, r.H, b}
	}
	return m
}()

// High finds the highest point in a rectangle: from a to b metres in direction hdg
// from p, over wide metres on each side.
func (f *Airfield) High(p Vec, hdg, a, b, wide float64) (top float64, at Vec, ok bool) {
	r := Reliefs[f.Map]
	if r == nil {
		return
	}
	const step = 1800.0
	u, v := DirVec(hdg), DirVec(hdg+90)
	n, m := int(math.Ceil((b-a)/step)), int(math.Ceil(2*wide/step))
	for i := 0; i <= n; i++ {
		for j := 0; j <= m; j++ {
			x := p.Add(u.Mul(a + (b-a)*float64(i)/math.Max(1, float64(n)))).Add(v.Mul(-wide + 2*wide*float64(j)/math.Max(1, float64(m))))
			lat, lon := f.Geo(x)
			h, in := r.At(lat, lon)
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

// Around finds the highest point around a position.
func (f *Airfield) Around(p Vec, radius float64) (top float64, at Vec, ok bool) {
	r := Reliefs[f.Map]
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
			if h, in := r.At(lat, lon); in && (h > top || !ok) {
				top, at, ok = h, q, true
			}
		}
	}
	return
}

// clearFinal tells whether the relief allows vectoring to a runway: around the
// vectoring legs, under the glide path and at the intercept level.
func (f *Airfield) clearFinal(rwy string) bool {
	hdg := Norm360(f.RwyHdg(rwy) + 180)
	thr := f.From(rwy, 0, 0)
	if top, _, ok := f.High(thr, hdg, config.Terrain.VectorBehind, config.Terrain.VectorAhead, config.Terrain.VectorAside); !ok || top+config.Terrain.Margin > f.ElevFt+config.Terrain.VectorHeight {
		return false
	}
	if top, _, _ := f.High(thr, hdg, config.Terrain.InterceptFrom, config.Terrain.InterceptTo, config.Terrain.InterceptAside); top+config.Terrain.Margin > f.ElevFt+config.Terrain.InterceptHeight {
		return false
	}
	for d := 3.0; d < 7; d++ {
		if top, _, _ := f.High(thr, hdg, d*Nm, (d+1)*Nm, config.Terrain.GlideAside); top+config.Terrain.GlideMargin > f.ElevFt+d*GlideFt+50 {
			return false
		}
	}
	return true
}

func Up500(v float64) int { return int(math.Ceil(v/500) * 500) }
