package mission

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ogma/internal/domain/geo"
)

func TestRealWeather(t *testing.T) {
	body := `{"latitude":41.6,"current_units":{"time":"unixtime"},"current":{"time":1798484400,"interval":900,"temperature_2m":9.4,"dew_point_2m":7.1,"pressure_msl":1002.6,"cloud_cover_low":96,"cloud_cover_mid":80,"cloud_cover_high":10,"visibility":7400.0,"precipitation":0.6,"weather_code":61,"wind_speed_10m":14.2,"wind_direction_10m":350,"wind_gusts_10m":27,"wind_speed_800hPa":30,"wind_direction_800hPa":300,"wind_speed_400hPa":50,"wind_direction_400hPa":280,"wind_speed_300hPa":null,"wind_direction_300hPa":null}}`
	code := 200
	var asked string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.URL.RawQuery
		w.WriteHeader(code)
		w.Write([]byte(body))
	}))
	defer s.Close()
	defer func(u string) { realwxURL = u }(realwxURL)
	realwxURL = s.URL
	w, err := FetchWx(context.Background(), geo.Batumi)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(asked, "latitude=41.6") || w.At != 1798484400 || w.Temp != 9 || w.QNH != 1003 || w.Vis != 7 || w.Fog || w.Turb != 5 || !strings.HasPrefix(w.Cloud, "Rainy") {
		t.Errorf("%s %+v", asked, w)
	}
	if w.Wind != [3]MizWind{{350, 14}, {300, 30}, {280, 50}} {
		t.Error(w.Wind)
	}
	code = 500
	if _, err := FetchWx(context.Background(), geo.Batumi); err == nil {
		t.Error("service failure not reported")
	}
	code, body = 200, `{"error":true}`
	if _, err := FetchWx(context.Background(), geo.Batumi); err == nil {
		t.Error("empty response accepted")
	}
	s.Close()
	if _, err := FetchWx(context.Background(), geo.Batumi); err == nil {
		t.Error("offline not reported")
	}
}

// Every sky gives a cloud preset that exists, a base within its limits, and a
// valid mission.
func TestRealWeatherSkies(t *testing.T) {
	num := func(x float64) *float64 { return &x }
	for lo := 0.0; lo <= 100; lo += 10 {
		for mid := 0.0; mid <= 100; mid += 50 {
			for _, spread := range []float64{0, 3, 12, 30} {
				w, err := wxOf(map[string]*float64{"temperature_2m": num(15), "dew_point_2m": num(15 - spread), "pressure_msl": num(1013), "wind_speed_10m": num(5), "wind_direction_10m": num(90),
					"cloud_cover_low": num(lo), "cloud_cover_mid": num(mid), "cloud_cover_high": num(50), "visibility": num(400 + 1000*spread)}, 0)
				if err != nil || w.Cloud == "" || w.Base <= 0 || w.Fog != (spread < 2) {
					t.Fatalf("%v %v %v : %+v %v", lo, mid, spread, w, err)
				}
				q := Ask{Map: "Caucase", From: "Batumi", To: "Batumi", Plane: "F-16C_50", Side: "blue", Start: "froid", Fuel: 100, Alt: 5000, Call: 1, CallN: 1, Date: "2016-06-21", Time: "09:00",
					Cloud: w.Cloud, Base: w.Base, Temp: w.Temp, QNH: w.QNH, Wind: w.Wind, Turb: w.Turb, Vis: w.Vis, Fog: w.Fog, FogVis: w.FogVis, FogTop: w.FogTop, Kind: "mixte", Every: 5}
				if _, _, _, err := Make(q, func(s string) string { return s }); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}
