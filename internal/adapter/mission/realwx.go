package mission

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strings"
	"time"

	"ogma/internal/adapter/online"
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
	ctx, stop := context.WithTimeout(ctx, 12*time.Second)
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

// wxOf turns the forecast into DCS settings.
func wxOf(v map[string]*float64, elev float64) (*realWx, error) {
	for _, k := range []string{"temperature_2m", "pressure_msl", "wind_speed_10m", "wind_direction_10m"} {
		if v[k] == nil {
			return nil, errors.New("données incomplètes")
		}
	}
	get := func(k string, d float64) float64 {
		if x := v[k]; x != nil {
			return *x
		}
		return d
	}
	w := &realWx{Temp: math.Round(get("temperature_2m", 15)), QNH: math.Round(get("pressure_msl", 1013)), At: int64(get("time", 0)), FogVis: 1500, FogTop: 600}

	at := func(l string) (geo.Vec, bool) {
		s, d := v["wind_speed_"+l], v["wind_direction_"+l]
		if s == nil || d == nil {
			return geo.Vec{}, false
		}
		return geo.DirVec(*d).Mul(*s), true
	}
	ground, _ := at("10m")
	low, ok := at("800hPa") // about 2,000 m
	if !ok {
		low = ground.Mul(1.5)
	}
	high := low.Mul(1.5)
	a, okA := at("400hPa") // about 7,200 m
	b, okB := at("300hPa") // about 9,200 m
	if okA && okB {
		high = a.Mul(0.6).Add(b.Mul(0.4)) // 8,000 m
	} else if okA {
		high = a
	}
	for i, x := range []geo.Vec{ground, low, high} {
		w.Wind[i] = MizWind{Dir: math.Mod(math.Round(x.Hdg()), 360), Kt: math.Round(x.Len())}
	}
	switch g := get("wind_gusts_10m", 0) - ground.Len(); {
	case g >= 25:
		w.Turb = 35
	case g >= 15:
		w.Turb = 15
	case g >= 8:
		w.Turb = 5
	}

	code, vis := int(get("weather_code", 0)), get("visibility", 80000)
	w.Vis = max(1, math.Round(vis/1000))
	if vis >= 20000 {
		w.Vis = 80 // the model tops out: it is fine weather
	}
	if code == 45 || code == 48 || vis < 1500 {
		w.Fog, w.FogVis, w.Vis = true, max(100, min(math.Round(vis/100)*100, 5000)), max(w.Vis, 10)
	}

	// The base comes from the gap between temperature and dew point.
	t := get("temperature_2m", 15)
	base := elev + max(100, (t-get("dew_point_2m", t-8))*125)
	lo, mid, hi := get("cloud_cover_low", 0), get("cloud_cover_mid", 0), get("cloud_cover_high", 0)
	wet := get("precipitation", 0) >= 0.1 && code >= 51
	var l []string
	switch {
	case wet && lo+mid >= 50:
		l = []string{"RainyPreset1", "RainyPreset2"}
	case lo >= 87:
		l = []string{"Preset21", "Preset26", "Preset24"}
	case lo >= 50:
		l = []string{"Preset13", "Preset15", "Preset17"}
	case lo >= 25:
		l = []string{"Preset7", "Preset6", "Preset3"}
	case lo >= 10:
		l = []string{"Preset2", "Preset1"}
	case mid >= 87:
		l, base = []string{"Preset20"}, 3500
	case mid >= 25:
		l, base = []string{"Preset10"}, 3800
	case hi >= 40:
		l, base = []string{"Preset8"}, 5400
	}
	best := math.Inf(1)
	for _, n := range l {
		for _, c := range MizAll().Clouds {
			if c[0] != n {
				continue
			}
			b := max(c[3].(float64), min(c[4].(float64), base))
			if d := math.Abs(b - base); d < best-1 {
				best, w.Cloud, w.Base = d, n, math.Round(b/geo.Ft/100)*100
			}
		}
	}
	return w, nil
}
