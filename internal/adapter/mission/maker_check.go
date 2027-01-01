package mission

import (
	"errors"
	"fmt"
	"slices"

	"ogma/internal/domain/geo"
)

func (k *mizMaker) bad(s string, a ...any) error { return errors.New(fmt.Sprintf(k.tr(s), a...)) }

// check finds what the settings name, and brings the values back within their limits.
func (k *mizMaker) check() error {
	if err := k.checkPlace(); err != nil {
		return err
	}
	if err := k.checkPlayers(); err != nil {
		return err
	}
	q := &k.q
	q.limitTraffic()
	q.limitSupport()
	if q.Start == "bateau" && q.Boat == "" {
		return k.bad("Choisis un porte-avions pour en décoller.")
	}
	q.limitAreas()
	q.limitWeather()
	if len([]rune(q.Name)) > 40 {
		q.Name = string([]rune(q.Name)[:40])
	}
	return nil
}

// checkPlace finds the map and the two airfields.
func (k *mizMaker) checkPlace() error {
	q := &k.q
	if l := geo.LandOf(q.Map); l.Dcs != "" && !l.Parking {
		return k.bad(q.Map + " : les numéros de parking de cette carte ne sont publiés nulle part, la mission serait fausse.")
	}
	if k.m = k.t.Maps[q.Map]; k.m == nil {
		return k.bad("Carte inconnue.")
	}
	k.rel = geo.Reliefs[q.Map]
	if q.To == "" {
		q.To = q.From
	}
	k.f, k.to = geo.FieldNamed(q.Map, q.From), geo.FieldNamed(q.Map, q.To)
	k.g, k.gto = k.m.Air[q.From], k.m.Air[q.To]
	if k.f == nil || k.to == nil || k.g == nil || k.gto == nil {
		return k.bad("Terrain inconnu.")
	}
	return nil
}

// checkPlayers finds the aircraft of each player.
func (k *mizMaker) checkPlayers() error {
	q := &k.q
	if k.pl = k.t.Plane(q.Plane); k.pl == nil || !k.pl.Fly {
		return k.bad("Avion inconnu.")
	}
	if q.Side != "red" {
		q.Side = "blue"
	}
	if !slices.Contains(mizStarts, q.Start) {
		q.Start = "froid"
	}
	q.Seats = InRange(q.Seats, 1, 8, 1)
	q.Host = q.Host || q.Seats > 1
	k.seats = []*mizPlane{k.pl}
	for i := 1; i < q.Seats; i++ {
		p := k.pl
		if i <= len(q.Mates) && q.Mates[i-1] != "" {
			if p = k.t.Plane(q.Mates[i-1]); p == nil || !p.Fly {
				return k.bad("Avion inconnu.")
			}
		}
		k.seats = append(k.seats, p)
	}
	q.Fuel = InRange(q.Fuel, 10, 100, 100)
	q.Alt = InRange(q.Alt, 500, 45000, 10000)
	q.Dist = InRange(q.Dist, 5, 80, 20)
	q.Call, q.CallN = InRange(q.Call, 1, 8, 4), InRange(q.CallN, 1, 9, 1)
	return nil
}
