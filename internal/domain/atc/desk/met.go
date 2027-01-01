package desk

import (
	"math"

	"ogma/internal/config"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/traffic"
)

// Met is the weather, the pressure and the altitudes that depend on it.
type Met struct {
	*State
	Radio *Radio

	Wx model.Weather
}

func (e *Met) QnhText() string {
	if e.QNH == 0 {
		return ""
	}
	return e.Radio.Press("QNH", "altimeter", e.QNH) + ", "
}

// Mva raises a vectoring altitude above the relief of the next leg.
func (e *Met) Mva(o *traffic.Track, hdg float64, base int) int {
	top, _, ok := e.F.High(o.Pos, hdg, config.Terrain.Behind, config.Terrain.Ahead, config.Terrain.Aside)
	if !ok {
		return base
	}
	return max(base, geo.Up500(top+config.Terrain.Margin))
}

// intercept is the level given to join the centreline: 2000 feet above the
// airfield, higher if the relief requires it, always below the glide path.
func (e *Met) intercept(p *model.Pilot, o *traffic.Track) int {
	alt := e.VecFt(2000)
	d, _ := e.F.Rel(p.Rwy, o.Pos)
	if top, _, ok := e.F.High(o.Pos, e.F.RwyHdg(p.Rwy), 0, math.Max(d-config.Terrain.Final, config.Terrain.FinalMin), config.Terrain.FinalAside); ok {
		slope := int((e.F.ElevFt+d/geo.Nm*geo.GlideFt-300)/500) * 500
		alt = max(alt, min(geo.Up500(top+config.Terrain.Margin), slope))
	}
	p.VecAlt = alt
	return alt
}

// Above raises an altitude above the relief near a point.
func (e *Met) Above(p geo.Vec, radius float64, base int) int {
	if top, _, ok := e.F.Around(p, radius); ok {
		return max(base, geo.Up500(top+config.Terrain.Margin))
	}
	return base
}

// MissedAlt is the go-around altitude, on the pattern side.
func (e *Met) MissedAlt(rwy string) int {
	c := e.F.Center().Add(geo.DirVec(e.F.RwyHdg(rwy) + 90*float64(e.F.PatternSide(rwy))).Mul(config.Terrain.Downwind))
	return e.Above(c, config.Terrain.Downwind, e.VecFt(3000))
}

// Lowest is the minimum altitude around an aircraft, with a 1000 foot margin.
func (e *Met) Lowest(o *traffic.Track) int {
	low := e.VecFt(1000)
	if top, _, ok := e.F.Around(o.Pos, config.Terrain.Around); ok && o.Pos.Sub(e.F.Center()).Len() > config.Terrain.Around {
		low = geo.Up500(top + config.Terrain.Margin)
	}
	return low
}

// SafeAlt answers a question about the relief.
func (e *Met) SafeAlt(p *model.Pilot) {
	pos, from := e.F.Center(), "of "+e.F.Name
	if o := e.Track(p); o != nil && !o.Ground {
		pos, from = o.Pos, "of your position"
	}
	top, at, ok := e.F.Around(pos, config.Terrain.SafeRadius)
	if !ok {
		e.Radio.Say(p, "", "", "terrain information not available, own terrain separation")
		return
	}
	v := at.Sub(pos)
	e.Radio.Say(p, "", "", "minimum safe altitude %s within %.0f miles %s, highest ground %d feet, %s %s", e.SafeLvl(geo.Up500(top+config.Terrain.Margin)), config.Terrain.SafeRadius/geo.Nm, from, phrase.Round(top, 100), phrase.Miles(v.Len()), phrase.Cardinal(v.Hdg()))
}

// LowAlert warns a vectored or IFR aircraft descending towards the relief.
func (e *Met) LowAlert(p *model.Pilot, o *traffic.Track) {
	if o.Ground || o.GS < config.Terrain.AlertSpeed || !p.Vector && !p.IFR.Fix && !(p.IFR.On && (p.Phase == model.PhEnroute || p.Phase == model.PhInbound || p.Phase == model.PhDep)) {
		return
	}
	if o.Pos.Sub(e.F.Center()).Len() < config.Terrain.NoAlert || p.IFR.Fix && e.OnAxis(p, o, 1) {
		return // departing or on final
	}
	top, _, ok := e.F.High(o.Pos, o.Trk, 0, o.GS*geo.Kt*60, config.Terrain.AlertAside)
	low := o.AltFt + math.Min(0, o.VS)*0.5
	if e.Now().Sub(p.LastAt) < config.Terrain.AfterTalk {
		low = o.AltFt // it is still carrying out the last instruction
	}
	if v := float64(p.VecAlt) - 200; v > 0 && o.AltFt > v {
		low = math.Max(low, v) // a requested descent stops at the given altitude
	}
	if !ok || low > top+config.Terrain.AlertUnder || !e.Once(p, "low", config.Terrain.AlertEvery) {
		return
	}
	e.Radio.Say(p, "", "", "low altitude alert, check your altitude immediately, climb %s", e.SafeLvl(geo.Up500(top+config.Terrain.Margin)))
}
