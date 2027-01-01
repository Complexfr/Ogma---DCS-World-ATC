package mission

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strings"

	"ogma/internal/adapter/online"
	"ogma/internal/config"
	"ogma/internal/domain/geo"
)

// Real weather for the mission maker: the forecast for the hour, taken from
// Open-Meteo (free, no account or key, CC BY 4.0 data). Only the airfield position
// is sent. Without a connection, nothing changes.

var realwxURL = "https://api.open-meteo.com/v1/forecast"

var realwxAsk = []string{"temperature_2m", "dew_point_2m", "pressure_msl", "cloud_cover_low", "cloud_cover_mid", "cloud_cover_high", "visibility", "precipitation", "weather_code",
	"wind_speed_10m", "wind_direction_10m", "wind_gusts_10m", "wind_speed_800hPa", "wind_direction_800hPa", "wind_speed_400hPa", "wind_direction_400hPa", "wind_speed_300hPa", "wind_direction_300hPa"}

// realWx is the weather part of Ask, with the time of the data.
type realWx struct {
	Cloud          string
	Base           float64
	Temp, QNH, Vis float64
	Turb           float64
	Wind           [3]MizWind
	Fog            bool
	FogVis, FogTop float64
	At             int64 // seconds, UTC
}

func FetchWx(ctx context.Context, f *geo.Airfield) (*realWx, error) {
	q := url.Values{"latitude": {fmt.Sprintf("%.3f", f.Lat)}, "longitude": {fmt.Sprintf("%.3f", f.Lon)}, "current": {strings.Join(realwxAsk, ",")}, "wind_speed_unit": {"kn"}, "timeformat": {"unixtime"}}
	ctx, stop := context.WithTimeout(ctx, config.Online.Forecast)
	defer stop()
	r, err := online.Get(ctx, realwxURL+"?"+q.Encode())
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	var v struct{ Current map[string]*float64 }
	if err := json.NewDecoder(r.Body).Decode(&v); err != nil {
		return nil, errors.New("réponse illisible")
	}
	return wxOf(v.Current, f.ElevFt*geo.Ft)
}

// forecast holds the values received, by name. A missing one is absent or nil.
type forecast map[string]*float64

func (v forecast) get(k string, d float64) float64 {
	if x := v[k]; x != nil {
		return *x
	}
	return d
}

// wind reads the wind at a level, ok is false if it is missing.
func (v forecast) wind(level string) (w geo.Vec, ok bool) {
	s, d := v["wind_speed_"+level], v["wind_direction_"+level]
	if s == nil || d == nil {
		return geo.Vec{}, false
	}
	return geo.DirVec(*d).Mul(*s), true
}

// winds gives the wind at the three DCS levels: ground, 2,000 m and 8,000 m.
func (v forecast) winds() [3]geo.Vec {
	ground, _ := v.wind("10m")
	low, ok := v.wind("800hPa") // about 2,000 m
	if !ok {
		low = ground.Mul(1.5)
	}
	high := low.Mul(1.5)
	a, okA := v.wind("400hPa") // about 7,200 m
	b, okB := v.wind("300hPa") // about 9,200 m
	if okA && okB {
		high = a.Mul(0.6).Add(b.Mul(0.4)) // 8,000 m
	} else if okA {
		high = a
	}
	return [3]geo.Vec{ground, low, high}
}

// clouds gives the DCS cloud presets that suit the forecast, and the cloud base in metres.
// The airfield is at elev metres.
func (v forecast) clouds(elev float64) (presets []string, base float64) {
	// The base comes from the gap between temperature and dew point.
	t := v.get("temperature_2m", 15)
	base = elev + max(100, (t-v.get("dew_point_2m", t-8))*125)
	lo, mid, hi := v.get("cloud_cover_low", 0), v.get("cloud_cover_mid", 0), v.get("cloud_cover_high", 0)
	wet := v.get("precipitation", 0) >= 0.1 && int(v.get("weather_code", 0)) >= 51
	switch {
	case wet && lo+mid >= 50:
		return []string{"RainyPreset1", "RainyPreset2"}, base
	case lo >= 87:
		return []string{"Preset21", "Preset26", "Preset24"}, base
	case lo >= 50:
		return []string{"Preset13", "Preset15", "Preset17"}, base
	case lo >= 25:
		return []string{"Preset7", "Preset6", "Preset3"}, base
	case lo >= 10:
		return []string{"Preset2", "Preset1"}, base
	case mid >= 87:
		return []string{"Preset20"}, 3500
	case mid >= 25:
		return []string{"Preset10"}, 3800
	case hi >= 40:
		return []string{"Preset8"}, 5400
	}
	return nil, base
}

// wxOf turns the forecast into DCS settings.
func wxOf(v forecast, elev float64) (*realWx, error) {
	for _, k := range []string{"temperature_2m", "pressure_msl", "wind_speed_10m", "wind_direction_10m"} {
		if v[k] == nil {
			return nil, errors.New("données incomplètes")
		}
	}
	w := &realWx{Temp: math.Round(v.get("temperature_2m", 15)), QNH: math.Round(v.get("pressure_msl", 1013)), At: int64(v.get("time", 0)), FogVis: 1500, FogTop: 600}
	winds := v.winds()
	for i, x := range winds {
		w.Wind[i] = MizWind{Dir: math.Mod(math.Round(x.Hdg()), 360), Kt: math.Round(x.Len())}
	}
	switch g := v.get("wind_gusts_10m", 0) - winds[0].Len(); {
	case g >= 25:
		w.Turb = 35
	case g >= 15:
		w.Turb = 15
	case g >= 8:
		w.Turb = 5
	}

	code, vis := int(v.get("weather_code", 0)), v.get("visibility", 80000)
	w.Vis = max(1, math.Round(vis/1000))
	if vis >= 20000 {
		w.Vis = 80 // the model tops out: it is fine weather
	}
	if code == 45 || code == 48 || vis < 1500 {
		w.Fog, w.FogVis, w.Vis = true, max(100, min(math.Round(vis/100)*100, 5000)), max(w.Vis, 10)
	}
	w.Cloud, w.Base = nearestCloud(v.clouds(elev))
	return w, nil
}

// nearestCloud picks, among the presets, the one that can be the closest to the base, in
// metres. It returns the base it will have, in feet.
func nearestCloud(presets []string, base float64) (cloud string, feet float64) {
	best := math.Inf(1)
	for _, n := range presets {
		for _, c := range MizAll().Clouds {
			if c[0] != n {
				continue
			}
			b := max(c[3].(float64), min(c[4].(float64), base))
			if d := math.Abs(b - base); d < best-1 {
				best, cloud, feet = d, n, math.Round(b/geo.Ft/100)*100
			}
		}
	}
	return
}
