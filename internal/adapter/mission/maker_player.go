package mission

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"

	"ogma/internal/domain/geo"
	"ogma/internal/domain/station"
)

// mixed is a Lua table with both integer and named keys, like callsigns.
type mixed struct {
	s tb
	n map[int]any
}

// ---- Radios ----------------------------------------------------------------

func band(f float64) int {
	switch {
	case f >= 30 && f < 88:
		return 1
	case f >= 100 && f < 156:
		return 2
	case f >= 225 && f < 400:
		return 3
	}
	return 0
}

type mizChan struct {
	name string // in English, shown in the editor and the briefing
	f    []float64
}

// channels lists Ogma's stations, in channel order.
func (k *mizMaker) channels() []mizChan {
	n := k.f.Name
	l := []mizChan{{n + " Ground", k.f.Freqs(station.Ground)}, {n + " Tower", k.f.Freqs(station.Tower)}, {n + " Approach", k.f.Freqs(station.Approach)}}
	z := geo.ZoneOf[k.f]
	if z != nil && !z.Old {
		l = append(l, mizChan{z.Civil, z.FreqC})
		if z.Military != "" {
			l = append(l, mizChan{z.Military, z.FreqM})
		}
	}
	s := geo.SideFreqs[k.q.Map]
	add := func(ok bool, name, svc string) {
		if ok && len(s[svc]) > 0 {
			l = append(l, mizChan{name, s[svc]})
		}
	}
	add(k.q.Awacs, mizAwacs[k.q.AwacsCall-1], station.Awacs)
	if k.q.Tanker != "" {
		l = append(l, mizChan{"Tanker (DCS)", []float64{k.tankMhz}})
	}
	add(k.boat != 0, "Marshal", station.Marshal)
	add(k.boat != 0, "Carrier Tower", station.Boat)
	add(k.boat != 0, "Carrier Approach", station.BoatApp)
	add(k.q.Range, "Range Control", station.Range)
	if k.to != k.f {
		n = k.to.Name
		l = append(l, mizChan{n + " Approach", k.to.Freqs(station.Approach)}, mizChan{n + " Tower", k.to.Freqs(station.Tower)}, mizChan{n + " Ground", k.to.Freqs(station.Ground)})
	}
	if z != nil && !z.Old && z.Info != "" {
		l = append(l, mizChan{z.Info, z.FreqI})
	}
	if z != nil {
		l = append(l, mizChan{z.Station(station.Auto), z.FreqA})
	}
	return l
}

// radios fills the aircraft's preset channels, each radio within its bands.
// Without this, it keeps the DCS ones.
func (k *mizMaker) radios(pl *mizPlane, l []mizChan) (tb, map[string]string) {
	where := map[string]string{}
	out := map[int]any{}
	for i := 1; i <= 4; i++ {
		def := pl.Radio[strconv.Itoa(i)]
		if len(def) == 0 {
			continue
		}
		var bands [4]bool
		for _, f := range def {
			bands[band(f)] = true
		}
		ch, mod, names := map[int]any{}, map[int]any{}, map[int]any{}
		for j, f := range def {
			ch[j+1], mod[j+1], names[j+1] = f, 0, ""
			if band(f) == 1 {
				mod[j+1] = 1
			}
		}
		j := 0
		for _, c := range l {
			pick := 0.0
			for _, b := range []int{3, 2, 1} {
				for _, f := range c.f {
					if pick == 0 && bands[b] && band(f) == b && (b != 2 || f >= 118 && f < 150) {
						pick = f
					}
				}
			}
			if pick == 0 || j >= len(def) {
				continue
			}
			j++
			ch[j], names[j], mod[j] = pick, c.name, 0
			if band(pick) == 1 {
				mod[j] = 1
			}
			if where[c.name] == "" {
				where[c.name] = fmt.Sprintf("radio %d, %s %d", i, k.tr("canal"), j)
			}
		}
		out[i] = tb{"channels": ch, "modulations": mod, "channelsNames": names}
	}
	if len(out) == 0 {
		return nil, where
	}
	return tb{"r": out}, where
}

// ---- Weather ---------------------------------------------------------------

func (k *mizMaker) weather() (tb, error) {
	q := &k.q
	wind := tb{}
	for i, n := range []string{"atGround", "at2000", "at8000"} {
		wind[n] = tb{"speed": math.Round(q.Wind[i].Kt*geo.Kt*100) / 100, "dir": geo.Norm360(q.Wind[i].Dir + 180)}
	}
	clouds := tb{"thickness": 200, "density": 0, "base": 300, "iprecptns": 0}
	sky := k.tr("Ciel clair")
	if q.Cloud != "" {
		i := slices.IndexFunc(k.t.Clouds, func(c [5]any) bool { return c[0] == q.Cloud })
		if i < 0 {
			return nil, errors.New(k.tr("Nuages inconnus."))
		}
		c := k.t.Clouds[i]
		b := max(c[3].(float64), min(c[4].(float64), q.Base*geo.Ft))
		clouds["preset"], clouds["base"] = q.Cloud, math.Round(b)
		sky = fmt.Sprintf("%s, base %.0f ft", c[1], math.Round(b/geo.Ft/100)*100)
	}
	w := tb{"atmosphere_type": 0, "type_weather": 0, "modifiedTime": false, "name": "Ogma", "wind": wind, "clouds": clouds, "season": tb{"temperature": q.Temp}, "qnh": math.Round(q.QNH*0.750062*1000) / 1000,
		"cyclones": tb{}, "enable_dust": false, "dust_density": 0, "enable_fog": q.Fog, "fog": tb{"visibility": 0, "thickness": 0}, "visibility": tb{"distance": q.Vis * 1000},
		"groundTurbulence": q.Turb, "halo": tb{"preset": "auto"}}
	vis := fmt.Sprintf("%.0f km", q.Vis)
	if q.Fog {
		w["fog"] = tb{"visibility": q.FogVis, "thickness": math.Round(q.FogTop * geo.Ft)}
		vis = fmt.Sprintf(k.tr("%.0f m dans le brouillard, jusqu'à %.0f ft"), q.FogVis, q.FogTop)
	}
	k.say("Météo", sky)
	k.say("Visibilité", vis)
	// Wind as a magnetic heading, as on the radio.
	d := geo.Norm360(math.Round((q.Wind[0].Dir-k.f.MagVar)/10) * 10)
	if d == 0 {
		d = 360
	}
	k.say("Vent", fmt.Sprintf("%03.0f° / %.0f kt", d, q.Wind[0].Kt))
	k.say("Température et QNH", fmt.Sprintf("%.0f °C, %.0f hPa / %.2f inHg", q.Temp, q.QNH, q.QNH*0.02953))
	return w, nil
}
