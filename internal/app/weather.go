package app

import (
	"log"
	"time"

	"ogma/internal/adapter/dcs"
	"ogma/internal/domain/atc/model"
	"ogma/internal/domain/geo"
)

// onWeather receives the mission weather (lock held).
func (a *App) onWeather(m dcs.ExportMsg) {
	if a.cfg.Source != "dcs" {
		return
	}
	now := time.Now()
	fresh := a.e.Wx.At.IsZero()
	a.e.Wx = dcs.WeatherOf(m, now)
	// Mission surface wind: better than the one measured at the aircraft.
	if a.groundWind = !m.Dyn && m.WN != nil && m.WE != nil; a.groundWind {
		a.setWind(*m.WN, *m.WE)
	}
	if q := m.MmHg * 1.33322; a.e.QNH == 0 && q > 900 && q < 1085 {
		a.e.QNH = q
	}
	if fresh {
		log.Printf("Mission weather: %q, %s%s", m.Preset, a.e.WindText(), model.Trim(a.e.WxText()))
	}
}

func (a *App) setWind(north, east float64) {
	d, k := dcs.WindFrom(north, east)
	a.e.WindDir, a.e.WindKt, a.e.WindOK = geo.Norm360(d-a.e.F.GridVar), k, true
}

// staleWeather forgets the weather when the script no longer sends it.
func (a *App) staleWeather(now time.Time) {
	if !a.e.Wx.At.IsZero() && now.Sub(a.e.Wx.At) > 15*time.Second {
		a.e.Wx, a.groundWind = model.Weather{}, false
	}
}
