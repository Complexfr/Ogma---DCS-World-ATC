package sim

import (
	"math"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/traffic"
)

type simAC struct {
	ID, Typ   string
	Pos       geo.Vec
	Hdg       float64
	Spd, Alt  float64
	Q         []Wp
	Gnd       bool
	Wait      float64
	Loop      bool
	FixedHdg  float64
	targetAlt float64
	targetSpd float64
	homing    bool
	Side      string
	Heli      bool // helicopter, according to DCS
}

func (s *simAC) step(dt float64) (reached string) {
	if s.Wait > 0 {
		s.Wait -= dt
		s.Spd = 0
		return ""
	}
	want, alt, spd := s.Hdg, s.Alt, 0.0
	if s.FixedHdg >= 0 && s.targetSpd > 0 {
		want, alt, spd = s.FixedHdg, s.targetAlt, s.targetSpd
	} else if len(s.Q) > 0 {
		w := s.Q[0]
		v := w.P.Sub(s.Pos)
		want, alt, spd = v.Hdg(), w.Alt, w.Spd
		r := math.Max(12, s.Spd*geo.Kt*dt*1.2)
		if !s.Gnd {
			r = math.Max(r, s.Spd*geo.Kt*7)
			if w.Tag == "seuil" || w.Tag == "touche" {
				r = math.Max(60, s.Spd*geo.Kt*dt*1.2)
			}
		}
		if v.Len() < r {
			reached = w.Tag
			s.Q = s.Q[1:]
		}
	}
	rate, acc := 6.0, 6.0
	if s.Gnd {
		rate, acc = 60, 8
	}
	s.Hdg = geo.Norm360(s.Hdg + geo.Clamp(geo.AngDiff(want, s.Hdg), -rate*dt, rate*dt))
	s.Spd += geo.Clamp(spd-s.Spd, -acc*dt, acc*dt)
	vs := 2200.0 / 60
	s.Alt += geo.Clamp(alt-s.Alt, -vs*dt, vs*dt)
	s.Pos = s.Pos.Add(geo.DirVec(s.Hdg).Mul(s.Spd * geo.Kt * dt))
	return
}

func (s *simAC) Obs(f *geo.Airfield) traffic.Obs {
	lat, lon := f.Geo(s.Pos)
	agl := s.Alt * geo.Ft
	return traffic.Obs{ID: s.ID, Type: s.Typ, Lat: lat, Lon: lon, AltM: (f.ElevFt+s.Alt)*geo.Ft + 2, AGLm: agl + 2, Heli: s.Heli}
}
