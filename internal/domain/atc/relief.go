package atc

import (
	"math"
	"time"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/phrase"
	"ogma/internal/domain/traffic"
)

// mva raises a vectoring altitude above the relief of the next leg.
func (e *Engine) mva(o *traffic.Track, hdg float64, base int) int {
	top, _, ok := e.F.High(o.Pos, hdg, -2*geo.Nm, 9*geo.Nm, 3*geo.Nm)
	if !ok {
		return base
	}
	return max(base, geo.Up500(top+1000))
}

// intercept is the level given to join the centreline: 2000 feet above the
// airfield, higher if the relief requires it, always below the glide path.
func (e *Engine) intercept(p *Pilot, o *traffic.Track) int {
	alt := e.vecFt(2000)
	d, _ := e.F.Rel(p.Rwy, o.Pos)
	if top, _, ok := e.F.High(o.Pos, e.F.RwyHdg(p.Rwy), 0, math.Max(d-6*geo.Nm, geo.Nm), 1.5*geo.Nm); ok {
		slope := int((e.F.ElevFt+d/geo.Nm*318-300)/500) * 500
		alt = max(alt, min(geo.Up500(top+1000), slope))
	}
	p.VecAlt = alt
	return alt
}

// above raises an altitude above the relief near a point.
func (e *Engine) above(p geo.Vec, radius float64, base int) int {
	if top, _, ok := e.F.Around(p, radius); ok {
		return max(base, geo.Up500(top+1000))
	}
	return base
}

// missedAlt is the go-around altitude, on the pattern side.
func (e *Engine) missedAlt(rwy string) int {
	c := e.F.Center().Add(geo.DirVec(e.F.RwyHdg(rwy) + 90*float64(e.F.PatternSide(rwy))).Mul(5 * geo.Nm))
	return e.above(c, 5*geo.Nm, e.vecFt(3000))
}

// lowest is the minimum altitude around an aircraft, with a 1000 foot margin.
func (e *Engine) lowest(o *traffic.Track) int {
	low := e.vecFt(1000)
	if top, _, ok := e.F.Around(o.Pos, 6*geo.Nm); ok && o.Pos.Sub(e.F.Center()).Len() > 6*geo.Nm {
		low = geo.Up500(top + 1000)
	}
	return low
}

// safeAlt answers a question about the relief.
func (e *Engine) safeAlt(p *Pilot) {
	pos, from := e.F.Center(), "of "+e.F.Name
	if o := e.track(p); o != nil && !o.Ground {
		pos, from = o.Pos, "of your position"
	}
	top, at, ok := e.F.Around(pos, 25*geo.Nm)
	if !ok {
		e.say(p, "", "", "terrain information not available, own terrain separation")
		return
	}
	v := at.Sub(pos)
	e.say(p, "", "", "minimum safe altitude %s within 25 miles %s, highest ground %d feet, %s %s", e.SafeLvl(geo.Up500(top+1000)), from, phrase.Round(top, 100), phrase.Miles(v.Len()), phrase.Cardinal(v.Hdg()))
}

// lowAlert warns a vectored or IFR aircraft descending towards the relief.
func (e *Engine) lowAlert(p *Pilot, o *traffic.Track) {
	if o.Ground || o.GS < 80 || !p.Vector && !p.IFR.Fix && !(p.IFR.On && (p.Phase == PhEnroute || p.Phase == PhInbound || p.Phase == PhDep)) {
		return
	}
	if o.Pos.Sub(e.F.Center()).Len() < 6*geo.Nm || p.IFR.Fix && e.OnAxis(p, o, 1) {
		return // departing or on final
	}
	top, _, ok := e.F.High(o.Pos, o.Trk, 0, o.GS*geo.Kt*60, 300)
	low := o.AltFt + math.Min(0, o.VS)*0.5
	if e.Now().Sub(p.LastAt) < 25*time.Second {
		low = o.AltFt // it is still carrying out the last instruction
	}
	if v := float64(p.VecAlt) - 200; v > 0 && o.AltFt > v {
		low = math.Max(low, v) // a requested descent stops at the given altitude
	}
	if !ok || low > top+300 || !e.Once(p, "low", time.Minute) {
		return
	}
	e.say(p, "", "", "low altitude alert, check your altitude immediately, climb %s", e.SafeLvl(geo.Up500(top+1000)))
}
