package mission

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"ogma/internal/domain/geo"
)

// carrier places the ship in the nearest open water, facing the wind.
func (k *mizMaker) carrier() error {
	if k.q.Boat == "" {
		return nil
	}
	dist := k.nearestSea()
	if math.IsInf(dist, 1) {
		return errors.New(k.tr("Pas de mer assez proche de ce terrain pour un porte-avions. Choisis un autre terrain de départ ou retire le navire."))
	}
	hdg, run := k.intoWind()
	speed := max(5, min(30, 27-k.q.Wind[0].Kt)) * geo.Kt
	k.group++
	k.unit++
	k.boat = k.unit
	k.bx, k.by = k.put(k.blat, k.blon)
	ex, ey := k.put(offset(k.blat, k.blon, hdg, run))
	k.bhdg = hdgTo(k.bx, k.by, ex, ey)
	pts := tl{mizPoint("Turning Point", "Turning Point", k.bx, k.by, 0, speed, k.shipSignals()), mizPoint("Turning Point", "Turning Point", ex, ey, 0, speed, nil),
		mizPoint("Turning Point", "Turning Point", k.bx, k.by, 0, 15*geo.Kt, nil), mizPoint("Turning Point", "Turning Point", ex, ey, 0, speed, nil)}
	pts[0].(tb)["ETA_locked"] = true
	i := slices.IndexFunc(mizBoats, func(b mizShip) bool { return b.ID == k.q.Boat })
	name := mizBoats[i].Name
	k.ships[k.q.Side] = append(k.ships[k.q.Side], tb{"visible": false, "tasks": tb{}, "uncontrollable": false, "route": tb{"points": pts}, "groupId": k.group, "hidden": false, "x": k.bx, "y": k.by,
		"name": name, "start_time": 0, "units": tl{tb{"type": k.q.Boat, "transportable": tb{"randomTransportable": false}, "unitId": k.boat, "skill": "High", "x": k.bx, "y": k.by, "name": name,
			"heading": k.bhdg, "modulation": 0, "frequency": 127500000}}})
	if mizBoats[i].Kind != "" {
		k.note("%s : le module Supercarrier est nécessaire pour décoller du pont ou y apponter.", name)
	}
	t := fmt.Sprintf("%s, %.0f NM / %03.0f°, TACAN %dX", name, dist, geo.Norm360(math.Round(k.f.Local(k.blat, k.blon).Hdg())), k.q.BoatCh)
	if k.icls() {
		t += fmt.Sprintf(", ICLS %d", k.q.BoatIcls)
	}
	t += fmt.Sprintf(", BRC %03.0f°", geo.Norm360(math.Round(hdg-k.f.MagVar)))
	k.say("Porte-avions", t)
	k.say("Face au vent", fmt.Sprintf(k.tr("%.0f minutes, puis demi-tour"), run*geo.Nm/speed/60))
	if k.q.Start != "bateau" {
		k.wps = append(k.wps, mizWp{"CARRIER", k.blat, k.blon, 0})
	}
	return nil
}

// icls tells whether the ship has an American landing system.
func (k *mizMaker) icls() bool { return k.q.Boat != "KUZNECOW" }

// nearestSea places the ship in the open water nearest to the airfield. It returns the
// distance in miles, infinite if there is none.
func (k *mizMaker) nearestSea() float64 {
	const step = 0.1
	best := math.Inf(1)
	if k.rel == nil {
		return best
	}
	for i := -45; i <= 45; i++ {
		for j := -70; j <= 70; j++ {
			lat, lon := k.f.Lat+float64(i)*step, k.f.Lon+float64(j)*step
			d := k.f.Local(lat, lon).Len() / geo.Nm
			if d < best && d < 260 && k.openWater(lat, lon, 18) {
				best, k.blat, k.blon = d, lat, lon
			}
		}
	}
	return best
}

// openWater tells whether there is only sea within r miles.
func (k *mizMaker) openWater(lat, lon, r float64) bool {
	for az := 0.0; az < 360; az += 30 {
		for _, d := range []float64{r / 3, r * 2 / 3, r} {
			a, o := offset(lat, lon, az, d)
			if h, in := k.rel.At(a, o); !in || h > 0 {
				return false
			}
		}
	}
	h, in := k.rel.At(lat, lon)
	return in && h == 0
}

// intoWind finds the heading of the ship, as close to the wind as the coast allows, and
// how many miles it can sail.
func (k *mizMaker) intoWind() (hdg, run float64) {
	wind := k.q.Wind[0].Dir
	hdg = wind
	for _, d := range []float64{0, 30, -30, 60, -60, 90, -90, 120, -120, 150, -150, 180} {
		h, r := geo.Norm360(wind+d), 0.0
		for ; r < 40; r += 2 {
			a, o := offset(k.blat, k.blon, h, r+4)
			if v, in := k.rel.At(a, o); !in || v > 0 {
				break
			}
		}
		if r > run+8 {
			hdg, run = h, r
		}
	}
	return
}

// shipSignals turns on the TACAN and the landing systems of the ship.
func (k *mizMaker) shipSignals() tl {
	call, ch := "CVN", k.q.BoatCh
	mhz := 962 + float64(ch) - 1
	if ch > 63 {
		mhz = 1151 + float64(ch) - 64
	}
	tasks := tl{wrapped(1, "ActivateBeacon", tb{"type": 4, "AA": false, "callsign": call, "modeChannel": "X", "channel": ch, "system": 3, "unitId": k.boat, "bearing": true, "frequency": mhz * 1e6})}
	if k.icls() {
		tasks = append(tasks, wrapped(2, "ActivateICLS", tb{"type": 131584, "channel": k.q.BoatIcls, "unitId": k.boat}))
		if k.q.Boat != "LHA_Tarawa" {
			tasks = append(tasks, wrapped(3, "ActivateLink4", tb{"frequency": 336000000, "name": call, "unitId": k.boat}), wrapped(4, "ActivateACLS", tb{"name": call, "unitId": k.boat}))
		}
	}
	return tasks
}
