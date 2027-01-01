package cockpit

import (
	"log"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/app/core"
	"ogma/internal/config"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
)

// Sky receives the weather of the mission.
type Sky struct {
	*core.Base
}

// OnWeather receives the mission weather (lock held).
func (a *Sky) OnWeather(m dcs.ExportMsg) {
	if a.Cfg.Source != "dcs" {
		return
	}
	now := time.Now()
	fresh := a.E.Wx.At.IsZero()
	a.E.Wx = dcs.WeatherOf(m, now)
	// Mission surface wind: better than the one measured at the aircraft.
	if a.GroundWind = !m.Dyn && m.WN != nil && m.WE != nil; a.GroundWind {
		a.SetWind(*m.WN, *m.WE)
	}
	if q := m.MmHg * geo.HpaMmHg; a.E.QNH == 0 && q > 900 && q < 1085 {
		a.E.QNH = q
	}
	if fresh {
		log.Printf("Mission weather: %q, %s%s", m.Preset, a.E.WindText(), model.Trim(a.E.WxText()))
	}
}

func (a *Sky) SetWind(north, east float64) {
	d, k := dcs.WindFrom(north, east)
	a.E.WindDir, a.E.WindKt, a.E.WindOK = geo.Norm360(d-a.E.F.GridVar), k, true
}

// StaleWeather forgets the weather when the script no longer sends it.
func (a *Sky) StaleWeather(now time.Time) {
	if !a.E.Wx.At.IsZero() && now.Sub(a.E.Wx.At) > config.Dcs.MissionFresh {
		a.E.Wx, a.GroundWind = model.Weather{}, false
	}
}
